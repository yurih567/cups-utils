# cups-utils

Monorepo para **gerar e imprimir cupons térmicos** a partir de templates XML.

Não usa Chromium, Puppeteer nem WebKit. O cupom é layoutado em Go, renderizado em bitmap e enviado à impressora em ESC/POS (ou PNG para preview/CUPS).

## Visão geral

```
XML do cupom
    ↓
cups-template   → layout + render (PNG / ESC/POS)
    ↓
cups-drivers    → Init, Raster, Cut, Beep, Gaveta (por modelo)
    ↓
cups-printer    → monta o job e envia (TCP / CUPS / Windows / arquivo / stdout)
```

Em produção, o binário **`cups-print`** já embute template + drivers + transporte. Quem integra (Node, PHP, etc.) só precisa spawnar esse executável com o XML e o destino da impressora.

## Módulos

| Pasta | Função |
|-------|--------|
| [`cups-template`](cups-template/) | Parser XML, layout, fontes embutidas, render PNG e ESC/POS |
| [`cups-drivers`](cups-drivers/) | Dialetos por modelo (`generic`, `epson-t20`, `bematech`, …) |
| [`cups-printer`](cups-printer/) | CLI/lib que renderiza e envia o job à impressora |
| [`cups-examples`](cups-examples/) | Layouts de exemplo, `.env`, scripts Node e `make` do `cups-print` |

## Como funciona (térmica)

1. O XML descreve o cupom (`Page`, `Row`, `Text`, `Image`, …).
2. O motor calcula o layout e **desenha um bitmap** (usa fontes TrueType embutidas — a impressora recebe pontos, não texto).
3. A largura efetiva é a da **cabeça térmica** (ex.: 576 dots), não a largura nominal da bobina 80 mm.
4. O bitmap vira comandos `GS v 0` (raster) + feed/cut/beep/gaveta do modelo escolhido.
5. O payload vai por TCP `:9100`, fila CUPS raw, impressora do Windows (RAW), arquivo/device ou stdout.

Imagens no XML: arquivo relativo (`-assets`), URL `http(s)`, ou **`data:` embutido no XML** (recomendado em produção — sem pasta assets). Detalhes na seção [Exemplos de layout](#exemplos-de-layout-tipos-de-cupom).

## Requisitos

- **Go** 1.22+ (1.26 usado no desenvolvimento)
- **Node.js** 18+ (opcional, só para os exemplos em `cups-examples`)
- Impressora térmica compatível com **ESC/POS**, ou Bematech MP-4200 TH (o driver escolhe o modo sozinho)

## Início rápido

### 1. Gerar o binário de impressão

```bash
cd cups-examples
make          # → bin/cups-print
```

Cross-compile (inclui Windows):

```bash
make build    # → bin/cups-print-{os}-{arch}[.exe]
```

### 2. Imprimir um layout

```bash
./bin/cups-print \
  -template layouts/simple.xml \
  -model bematech \
  -dest 192.168.18.133
```

Com assets (logo, etc.):

```bash
./bin/cups-print \
  -template layouts/delivery.xml \
  -assets ./assets \
  -model bematech \
  -dest 192.168.18.133
```

### 3. Preview em PNG (Node)

```bash
cd cups-examples
node js/render-png.js simple
node js/render-png.js delivery
# → out/<layout>.png
```

### 4. Imprimir via Node

Configure `cups-examples/.env`:

```bash
cp .env.example .env
# PRINTER=192.168.18.133
# PRINTER_MODEL=bematech
```

```bash
node js/print-tcp.js simple
node js/print-tcp.js delivery
node js/print-dynamic.js print   # XML montado em JavaScript
```

O Node **não** renderiza o cupom: ele chama `bin/cups-print` (ou `go run` se o binário não existir).

## Destino da impressora (`-dest`)

Informe só o identificador — o protocolo é detectado automaticamente:

| Valor | Resolve para |
|-------|----------------|
| `192.168.0.10` | TCP JetDirect porta **9100** |
| `192.168.0.10:9100` | TCP |
| `TM20` | fila CUPS |
| `Elgin i9` | impressora instalada (no Windows) |
| `/dev/usb/lp0` | device (precisa existir) |
| `file:/tmp/x.bin` | arquivo de depuração |
| `stdout` | debug (bytes no terminal) |

Esquemas explícitos (`tcp://…`, `cups:…`, `win:…`, `file:…`) também são aceitos.

Um destino em `/dev` precisa ser um device existente. Se a impressora USB estiver desligada ou desconectada, o `cups-print` sai com `1` e não cria o arquivo. Se uma versão antiga deixou um arquivo comum no lugar (por exemplo, `/dev/usb/lp0`), ele é recusado: apague-o e reconecte a impressora. Fora de `/dev`, o arquivo é criado, o que serve para depuração (`-dest file:/tmp/x.bin`).

O `.env` com `PRINTER=…` fica no **serviço chamador** (ex.: Node). O `cups-printer` só recebe `-dest`.

### Impressora USB no Windows

Instale a impressora no Windows e passe o nome dela em `-dest`, como aparece em *Impressoras e scanners* (ou no `Get-Printer` do PowerShell):

```bat
cups-print-windows-amd64.exe -template cupom.xml -model generic -dest "Elgin i9"
```

- O cupom vai em modo RAW pelo spooler, sem passar pela formatação do driver. Serve o driver do fabricante ou o *Generic / Text Only*.
- Impressora compartilhada: `-dest "\\PC\Elgin"`. O prefixo `win:` força o uso do nome (`win:Caixa:2`).
- A saída `0` indica que o cupom entrou na fila do Windows. Com a impressora desligada, ele espera na fila e sai quando ela voltar.
- Porta (`COM3`, `USB001`) e caminho (`C:\x`) não são aceitos. No Linux e no macOS, `COM3` continua valendo como nome de fila CUPS.

## Modelos (`-model`)

| ID | Uso |
|----|-----|
| `generic` | ESC/POS comum (corte `GS V`) |
| `epson-t20` | Epson TM-T20 e T20X (576 pontos) |
| `epson-t88` | Epson TM-T88 (512 pontos) |
| `epson` | Epson com 512 pontos, mantido por compatibilidade; prefira os dois acima |
| `bematech` | Bematech MP-4200 **TH**, em modo ESC/Bema |
| `bematech-escpos` | Bematech MP-4200 **TH**, em modo ESC/POS |

Na MP-4200 TH, use `-model bematech`. Com `generic`, o corte `GS V` pode imprimir a letra **V**. O driver seleciona o modo a cada cupom, e a impressora continua nele até ser desligada.

A MP-4200 **HS** não aceita ESC/Bema: use `-model generic`.

Novos modelos: veja [`cups-drivers/README.md`](cups-drivers/README.md).

## Flags principais do `cups-print`

| Flag | Default | Descrição |
|------|---------|-----------|
| `-template` | `-` (stdin) | Caminho do XML |
| `-dest` | obrigatório | Identificador da impressora |
| `-model` | `generic` | Driver |
| `-assets` | vazio | Base path **só** para imagens com caminho relativo de arquivo |
| `-cut` | `true` | Cortar ao final |
| `-paper` | `80` | Largura do papel em mm: `58` ou `80` |
| `-feed` | `3` | Linhas antes do corte |
| `-beep` | `0` | Apitos |
| `-drawer` | `false` | Abrir gaveta |
| `-timeout` | vazio | Limite de tempo da impressão, como `20s` ou `1m30s`. Vazio ou `0` mantém os [limites padrão](cups-printer/README.md#limites-de-tempo) |

Flags booleanas (`-cut`, `-partial-cut`, `-drawer`) recebem o valor com `=`: use `-cut=false`, não `-cut false`. Argumentos sobrando são recusados com saída `1`, sem enviar nada.

## Avisos

Problemas que não impedem o cupom saem no stderr como `warning: ...`, sem mudar o código de saída: logo que não carregou, atributo desconhecido, medida limitada. Registre o stderr mesmo quando a saída for `0`; sem isso, um cupom sem logo passa despercebido.

## Códigos de saída

| Código | Significa | Pode tentar de novo? |
|--------|-----------|----------------------|
| `0` | A impressora ou a fila do sistema aceitou o cupom | Não precisa |
| `1` | Nada foi enviado (impressora desligada ou desconectada, fila inexistente, XML, destino ou flag inválida, tempo esgotado antes do envio) | Sim, depois de corrigir a causa |
| `3` | O envio começou e falhou ou esgotou o tempo; o papel pode ter saído | Não, pode duplicar |

Trate qualquer outro código, ou o processo encerrado à força, como o `3`. O `0` não confirma que o papel saiu: a lib ainda não consulta o status da impressora. Modelos como a MP-4200 têm comandos para isso (`DLE EOT`, `GS F8 1`), mas eles ainda não são usados.

## Exemplos de layout (tipos de cupom)

Todos ficam em [`cups-examples/layouts/`](cups-examples/layouts/). Componentes XML: `Page`, `Column`, `Row`, `Text`, `Image`, `Divider`, `Spacer`, `QRCode`, `Barcode`.

### Resumo

| Layout | Precisa de `-assets`? | O que demonstra |
|--------|------------------------|-----------------|
| `simple.xml` | Não | Cupom curto, só texto |
| `datauri-svg-base64.xml` | Não | Logo embutido em `data:…;base64` (SVG) |
| `datauri-svg.xml` | Não | Logo embutido em `data:` SVG URL-encoded |
| `datauri-png-base64.xml` | Não | Logo embutido em `data:…;base64` (PNG) |
| `demo.xml` | **Sim** | Logo como arquivo (`logo.svg` na pasta assets) |
| `receipt.xml` | **Sim** | Fechamento de pedido (mesa, senha, totais) |
| `delivery.xml` | **Sim** | Relatório para entrega (endereço, telefone) |

### 1. Sem imagem — `simple.xml`

Texto puro. Não use `-assets`.

```bash
./cups-examples/bin/cups-print \
  -template ./cups-examples/layouts/simple.xml \
  -model bematech \
  -dest 192.168.18.133 \
  -cut
```

### 2. Com imagem **sem** pasta assets (`data:` URI)

A imagem vai **dentro do XML**, no atributo `src` do `<Image>`.  
Nesse caso **não passe `-assets`** — não há arquivo externo.

Formatos aceitos no `data:`:

| Forma | Exemplo de `src` |
|-------|------------------|
| SVG em Base64 | `data:image/svg+xml;base64,PHN2Zy...` |
| SVG URL-encoded | `data:image/svg+xml,%3Csvg%20xmlns%3D...` |
| PNG em Base64 | `data:image/png;base64,iVBORw0KGgo...` |
| JPEG em Base64 | `data:image/jpeg;base64,/9j/4AAQ...` |

Trecho de XML:

```xml
<Image
  src="data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciLi4u"
  width="72"
  height="72"
  align="center"/>
```

Gerar o Base64 a partir de um arquivo:

```bash
# macOS
base64 -i logo.svg | tr -d '\n'

# Linux
base64 -w0 logo.svg
```

Depois monte: `data:image/svg+xml;base64,` + o resultado (ou `data:image/png;base64,` para PNG).

Layouts prontos para testar (já com o logo do projeto embutido):

```bash
BIN=./cups-examples/bin/cups-print
DEST=192.168.18.133   # ajuste o IP
MODEL=bematech

# SVG Base64 — sem -assets
$BIN -template ./cups-examples/layouts/datauri-svg-base64.xml \
  -model "$MODEL" -dest "$DEST" -cut

# SVG URL-encoded — sem -assets
$BIN -template ./cups-examples/layouts/datauri-svg.xml \
  -model "$MODEL" -dest "$DEST" -cut

# PNG Base64 — sem -assets
$BIN -template ./cups-examples/layouts/datauri-png-base64.xml \
  -model "$MODEL" -dest "$DEST" -cut
```

Preview PNG:

```bash
cd cups-examples
node js/render-png.js datauri-svg-base64
node js/render-png.js datauri-png-base64
```

**Produção:** o app gera o XML com o `data:` já preenchido (logo do cliente em Base64) e envia o XML inteiro no stdin do `cups-print`. Nenhuma pasta de imagens precisa ir junto do binário.

### 3. Com imagem em arquivo — `-assets`

Use quando o XML aponta para um arquivo relativo, por exemplo `src="logo.svg"`.

```xml
<Image src="logo.svg" width="72" height="72" align="center"/>
```

Aí `-assets` é a pasta onde esse arquivo está:

```bash
./cups-examples/bin/cups-print \
  -template ./cups-examples/layouts/demo.xml \
  -assets ./cups-examples/assets \
  -model bematech \
  -dest 192.168.18.133 \
  -cut
```

Também com assets:

```bash
# Fechamento de pedido
./cups-examples/bin/cups-print \
  -template ./cups-examples/layouts/receipt.xml \
  -assets ./cups-examples/assets \
  -model bematech -dest 192.168.18.133 -cut

# Relatório para entrega
./cups-examples/bin/cups-print \
  -template ./cups-examples/layouts/delivery.xml \
  -assets ./cups-examples/assets \
  -model bematech -dest 192.168.18.133 -cut
```

### 4. URL remota (opcional)

```xml
<Image src="https://exemplo.com/logo.svg" width="72" height="72"/>
```

Precisa de rede no momento da impressão. Em produção, prefira `data:` Base64 para não depender de internet.

### Quando usar cada abordagem

| Situação | Recomendação |
|----------|----------------|
| App gera cupom e já tem o logo em memória/bytes | `data:image/...;base64,...` no XML (**sem** `-assets`) |
| Layouts fixos em disco com pastinha de logos | arquivo relativo + `-assets` |
| Logo hospedado só na web | URL `https://…` (menos ideal offline) |
| Cupom só texto | sem `<Image>`, sem `-assets` |

Referência do motor XML: [`cups-template/README.md`](cups-template/README.md).

## Integração (produção)

1. Empacote o `cups-print` da plataforma alvo (`linux-amd64`, `windows-amd64`, …).
2. No app, faça spawn com XML (arquivo ou stdin) + `-dest` + `-model`.
3. **Não** dispare vários prints em paralelo na **mesma** impressora — os bytes ESC/POS se misturam. Use uma fila por destino.
4. Impressoras diferentes em paralelo: ok.

Exemplo conceitual (Node):

```js
import { spawn } from "node:child_process";
import { readFileSync } from "node:fs";

const xml = readFileSync("cupom.xml");
const child = spawn("./cups-print", [
  "-template", "-",
  "-model", "bematech",
  "-dest", "192.168.0.10",
], { stdio: ["pipe", "inherit", "inherit"] });

child.stdin.end(xml);
```

## Concorrência e performance

- Cada invocação do CLI = **um** cupom.
- Render local de um cupom simples costuma ser dezenas de ms; lentidão costuma vir de `go run`, rede ou buffer da impressora.
- Sempre use o binário compilado em produção (`make` / `make build`), não `go run`.
- Arquitetura atual é **raster** (bitmap). Modo texto nativo da impressora seria outro caminho (sem as mesmas liberdades de layout/SVG).

## Releases (CI)

Ao criar e enviar uma tag `v*`, o GitHub Actions gera os binários e anexa na **Release** da tag:

```bash
git tag v1.0.0
git push origin v1.0.0
```

Os testes rodam só nessa pipeline, em Linux e Windows, e a Release só sai se passarem. No Windows, uma impressora virtual confere se os bytes chegam sem alteração.

Para validar antes de publicar de vez, use uma tag com hífen (`v1.2.0-rc.1`): ela sai como pré-release.

Artefatos publicados:

| Arquivo | Plataforma |
|---------|------------|
| `cups-print-linux-amd64` | Linux x86_64 |
| `cups-print-linux-arm64` | Linux ARM64 |
| `cups-print-darwin-amd64` | macOS Intel |
| `cups-print-darwin-arm64` | macOS Apple Silicon |
| `cups-print-windows-amd64.exe` | Windows x64 |
| `cups-print-windows-arm64.exe` | Windows ARM |
| `checksums.txt` | SHA-256 de todos |

Página: [Releases](https://github.com/yurih567/cups-utils/releases)

### Usar o binário da Release

Baixe o arquivo da sua plataforma na Release. Se o XML usar só `data:` ou for só texto, **não precisa** de pasta `assets`.

**Linux / macOS**

```bash
chmod +x cups-print-linux-amd64

# sem assets (texto ou data: URI no XML)
./cups-print-linux-amd64 \
  -template cupom.xml \
  -model bematech \
  -dest 192.168.18.133 \
  -cut

# com arquivos de imagem relativos
./cups-print-linux-amd64 \
  -template cupom.xml \
  -assets ./assets \
  -model bematech \
  -dest 192.168.18.133 \
  -cut
```

Stdin:

```bash
cat cupom.xml | ./cups-print-linux-amd64 -template - -model bematech -dest 192.168.18.133
```

**Windows (cmd / PowerShell)**

```bat
REM sem assets
cups-print-windows-amd64.exe -template cupom.xml -model bematech -dest 192.168.18.133 -cut

REM impressora USB, pelo nome no Windows
cups-print-windows-amd64.exe -template cupom.xml -model bematech -dest "MP-4200 TH"

REM com pasta de imagens
cups-print-windows-amd64.exe -template cupom.xml -assets .\assets -model bematech -dest 192.168.18.133 -cut
```

**Com Node** (após baixar o binário):

```bash
export CUPS_PRINT_BIN=./cups-print-linux-amd64
node js/print-tcp.js simple
```

No Windows:

```bat
set CUPS_PRINT_BIN=cups-print-windows-amd64.exe
node js\print-tcp.js simple
```

Workflow: [`.github/workflows/release.yml`](.github/workflows/release.yml)

## Desenvolvimento

```bash
# testes
cd cups-drivers && go test ./...
cd ../cups-template && go test ./...
cd ../cups-printer && go test ./...

# printer multiplataforma (alternativa ao make do examples)
cd cups-printer && make build
```

## Documentação por módulo

- [cups-template](cups-template/README.md) — XML, layout, PNG, ESC/POS  
- [cups-drivers](cups-drivers/README.md) — modelos e novos drivers  
- [cups-printer](cups-printer/README.md) — CLI, destinos, biblioteca Go  
- [cups-examples](cups-examples/README.md) — layouts, Node, `.env`, Makefile  
