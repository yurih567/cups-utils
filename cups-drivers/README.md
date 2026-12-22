# cups-drivers

Catálogo compartilhado de comandos por modelo de impressora térmica.

Usado por:

- **cups-template** — `Init`, `ClearBuffer`, `LineEnd`, `Align*`, `Raster`
- **cups-printer** — `Feed`, `Cut`, `Beep`, `OpenDrawer`

## Uso

```go
import (
    drivers "cups-drivers"
    _ "cups-drivers/models" // registra generic, epson, bematech, ...
)

d := drivers.MustGet("generic")

body := append([]byte{}, d.Init()...)
body = append(body, d.ClearBuffer()...)
// ... raster / conteúdo gerado pelo template ...

tail := append(d.Feed(3), d.Cut(false)...)
tail = append(tail, d.Beep(1)...)
```

## Adicionar um novo modelo

1. Crie `models/<marca>.go`:

```go
package models

import drivers "cups-drivers"

func init() {
    drivers.Register(&MinhaMarca{})
}

type MinhaMarca struct{}

func (MinhaMarca) ID() string   { return "minhamarca" }
func (MinhaMarca) Name() string { return "Minha Marca" }

func (MinhaMarca) Init() []byte        { return []byte{0x1b, '@'} }
func (MinhaMarca) ClearBuffer() []byte { return []byte{0x1b, '@'} }
func (MinhaMarca) LineEnd() []byte     { return []byte{0x0a} }
func (MinhaMarca) AlignCenter() []byte { return []byte{0x1b, 'a', 1} }
func (MinhaMarca) AlignLeft() []byte   { return []byte{0x1b, 'a', 0} }

func (MinhaMarca) Raster(width, height int, data []byte) ([]byte, error) {
    return rasterGSv0(width, height, data) // ou envelope próprio
}

func (m MinhaMarca) Feed(lines int) []byte { /* ... */ return nil }
func (MinhaMarca) Cut(partial bool) []byte { return nil }
func (MinhaMarca) Beep(times int) []byte   { return nil }
func (MinhaMarca) OpenDrawer(pin int) []byte { return nil }

var _ drivers.Driver = MinhaMarca{}
```

2. Pronto — o `init()` registra no registry. Consumidores que já fazem `import _ "cups-drivers/models"` passam a enxergar o modelo sem mudança de switch.

## Modelos

| ID | Dialeto | Largura 80 mm | Largura 58 mm |
|----|---------|---------------|---------------|
| `generic` | ESC/POS comum | 576 | 384 |
| `epson` | Epson ESC/POS (larguras mantidas por compatibilidade) | 512 | 384 |
| `epson-t20` | Epson TM-T20, 203 dpi | 576 | 416 |
| `epson-t88` | Epson TM-T88, 180 dpi | 512 | 360 |
| `bematech` | Bematech MP-4200 TH em modo ESC/Bema | 576 | 384 |
| `bematech-escpos` | Bematech MP-4200 TH em modo ESC/POS | 576 | 384 |

Liste em runtime: `drivers.List()`.

### Comandos (hexadecimal)

| | `generic` | `epson`, `epson-t20`, `epson-t88` | `bematech` | `bematech-escpos` |
|---|---|---|---|---|
| Início | `1B 40` | `1B 40` | `1B 40 1D F9 20 00` | `1B 40 1D F9 20 01` |
| Corte total | `1D 56 00` | `1D 56 00` | `1B 69` | `1D 56 00` |
| Corte parcial | `1D 56 01` | `1D 56 01` | `1B 6D` | `1D 56 01` |
| Gaveta, pino 0 | `1B 70 00 19 FA` | `1B 70 00 19 FA` | `1B 76 C8` | `1B 70 00 19 FA` |
| Gaveta, pino 1 | `1B 70 01 19 FA` | `1B 70 01 19 FA` | `1B 80 C8` | `1B 70 01 19 FA` |
| Apito, N vezes (máx. 9) | `1B 42 N 02` | `1B 28 41 03 00 61 01 N` | `1B 28 41 04 00 01 C8 00 01`, repetido N vezes | `1B 28 41 05 00 61 64 N 02 02` |

### Bematech: escolha do modo

A MP-4200 TH tem dois conjuntos de comandos, ESC/Bema e ESC/POS, e só um fica ativo por vez.
Os mesmos bytes mudam de sentido: `ESC v` abre a gaveta em ESC/Bema, mas só informa o estado
do sensor de papel em ESC/POS; `GS V` corta em ESC/POS, mas não existe em ESC/Bema.

- **`bematech` é ESC/Bema.** Nas impressoras em que este projeto foi usado, `GS V` imprimia a
  letra V e `ESC i` cortava, o que indica esse modo. O raster `GS v 0` existe nos dois.
- **`Init()` força o modo** com `GS F9h 20h n`, para que o resultado não dependa da
  configuração da impressora. A troca é temporária. O comando que grava o modo na memória
  (`GS F9h 35h n`) não é usado.
- **O `ESC @` vem antes da troca.** Em ESC/POS ele volta ao modo em que a impressora foi
  ligada e poderia desfazer a escolha. Pelo mesmo motivo, `ClearBuffer()` devolve a mesma
  sequência de `Init()`, e não um `ESC @` sozinho.
- **Efeito colateral:** depois do cupom, a impressora continua no modo escolhido, em geral até
  ser desligada. Se outro programa usar a mesma impressora no outro modo, ele precisa
  selecionar o seu, ou use aqui o driver do modo em que ela está configurada.
- **Gaveta em ESC/Bema:** o pulso é de 200 ms. O manual dá a faixa de 50 a 250 em um ponto e
  de 50 a 200 em outro; 200 atende às duas.
- **Apito em ESC/Bema:** o comando só tem duração, sem repetição nem pausa. O driver o repete,
  mas os apitos podem soar emendados.

### Epson: apito, corte e largura

- O apito usa `ESC ( A`, função 97. O `ESC B` do `generic` não é um comando da Epson. A forma
  do comando foi confirmada para a TM-T88V, VI e VII. Para a TM-T20, o guia técnico da T20II só
  confirma que há um comando de apito com padrão sonoro; os parâmetros não foram verificados.
- O apito é opcional nessas impressoras e precisa ser habilitado nas configurações. O apito
  externo ocupa o conector da gaveta, e com ele habilitado a gaveta não funciona.
- TM-T20II, TM-T20IV, TM-T88IV e TM-T88V só têm guilhotina de corte parcial: o corte total também deixa
  um ponto preso.
- A TM-T20 imprime 420 pontos em papel de 58 mm; o driver usa 416 para fechar bytes inteiros
  do raster. A TM-T88V imprime 360, então o `epson`, com 384, pode cortar a borda direita
  nesse papel. Prefira `epson-t88`.

Um driver com largura própria em 58 mm implementa `drivers.NarrowPaperPrinter`; sem isso, vale
384.

### Fontes

- [MP-4200 TH Programmer's Manual, rev. 1.0](https://www.bztech.com.br/arquivos/manual-programacao-bematech-mp-4200-th.pdf), capítulos 2 a 4
- [TM-T20II Technical Reference Guide, rev. D](https://www.gettrx.com/wp-content/uploads/2023/06/tm-t20ii_trg_en_revd.pdf)
- [TM-T88V Technical Reference Guide, rev. E](https://files.support.epson.com/pdf/pos/bulk/tmt88v_trg_reve.pdf)
- [Epson `ESC ( A`, função 97](https://download4.epson.biz/sec_pubs/pos/reference_en/escpos/esc_lparen_ca_fn97.html), lida por trechos de busca, não na íntegra
