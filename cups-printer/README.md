# cups-printer

Serviço CLI que recebe um XML compatível com o `cups-template`, escolhe o driver (`cups-drivers`), renderiza o cupom e envia para a impressora — com sinais de corte, apito e gaveta.

## Fluxo

```
XML + model + dest + beep/drawer
        ↓
cups-template (lib) → corpo ESC/POS
        ↓
cups-drivers → Feed / Cut / Beep / OpenDrawer
        ↓
transport (CUPS raw | Windows RAW | TCP 9100 | file | stdout)
```

## Build

Local (máquina atual):

```bash
go build -o print ./cmd/print
# ou
make local
```

Multiplataforma (100% Go, `CGO_ENABLED=0`):

```bash
make build
```

Gera em `dist/` no padrão de mercado `print-{os}-{arch}`:

```
dist/print-linux-amd64
dist/print-linux-arm64
dist/print-darwin-amd64
dist/print-darwin-arm64
dist/print-windows-amd64.exe
dist/print-windows-arm64.exe
```

PHP/Node/etc. só precisam do binário da plataforma alvo e spawnar o processo.

## Uso

```bash
./print \
  -template ../cups-template/templates/receipt.xml \
  -model epson \
  -dest MinhaImpressora \
  -beep 1 \
  -drawer \
  -assets ../cups-template/assets
```

Stdin:

```bash
cat cupom.xml | ./print -template - -model bematech -dest 192.168.0.10 -beep 1
```

Debug (bytes no terminal):

```bash
./print -template cupom.xml -dest stdout > cupom.bin
```

## Flags

| Flag | Default | Descrição |
|------|---------|-----------|
| `-template` | `-` | Path do XML ou `-` (stdin) |
| `-model` | `generic` | ID do driver (`generic`, `epson-t20`, `epson-t88`, `bematech`, …; veja a [lista](../cups-drivers/README.md#modelos)) |
| `-dest` | obrigatório | Identificador da impressora (protocolo auto) |
| `-beep` | `0` | Vezes do apito (`0` = off) |
| `-drawer` | `false` | Abrir gaveta |
| `-drawer-pin` | `0` | Pino da gaveta: `0` ou `1` |
| `-cut` | `true` | Cortar ao final |
| `-partial-cut` | `false` | Corte parcial |
| `-feed` | `3` | Linhas antes do corte |
| `-paper` | `80` | Largura do papel em mm: `58` ou `80` (prevalece sobre o `width` do `<Page>`) |
| `-assets` | vazio | Base path de imagens relativas |
| `-timeout` | vazio | Limite de tempo da impressão, como `20s` ou `1m30s`. Vazio ou `0` mantém os [limites padrão](#limites-de-tempo) |

Flags booleanas (`-cut`, `-partial-cut`, `-drawer`) recebem o valor com `=`: use `-cut=false`, não `-cut false`. Argumentos sobrando são recusados com saída `1`, sem enviar nada.

### Limites de tempo

| Etapa | Sem `-timeout` | Com `-timeout` |
|-------|----------------|----------------|
| Conectar por TCP | 10 s | 10 s ou o que restar do limite, o que for menor |
| Escrever por TCP | 30 s (120 s acima de 32 KB) | O que restar do limite |
| Fila CUPS (`lpstat` e `lp`) | Sem limite | O que restar do limite |
| Impressora no Windows | Sem limite | Verificado antes de cada bloco de 64 KB; uma chamada já em andamento ao Windows não é interrompida |
| Device, arquivo e stdout | Sem limite | Só impede o início; uma escrita em andamento não é interrompida |

O limite conta a partir da leitura do XML e inclui a renderização, que não é interrompida no meio. Se ele acabar antes do envio, a saída é `1`; se acabar com o envio em andamento, é `3`.

Fonte fixa embutida no `cups-template` (estilo Arial). Não há flag `-fonts`.

## Avisos

Problemas que não impedem o cupom (logo que não carregou, atributo desconhecido) saem no stderr como `warning: ...`, sem mudar o código de saída. Na biblioteca, receba-os em `job.Job.Warn`.

## Códigos de saída

| Código | Significa | Pode tentar de novo? |
|--------|-----------|----------------------|
| `0` | A impressora ou a fila do sistema aceitou o cupom | Não precisa |
| `1` | Nada foi enviado (impressora desligada ou desconectada, fila inexistente, XML, destino ou flag inválida, tempo esgotado antes do envio) | Sim, depois de corrigir a causa |
| `3` | O envio começou e falhou ou esgotou o tempo; o papel pode ter saído | Não, pode duplicar |

Trate qualquer outro código, ou o processo encerrado à força, como o `3`. O `0` não confirma que o papel saiu: a lib ainda não consulta o status da impressora. Modelos como a MP-4200 têm comandos para isso (`DLE EOT`, `GS F8 1`), mas eles ainda não são usados.

## Destinos (`-dest`)

O chamador passa só o identificador — o protocolo é detectado automaticamente:

| Valor | Resolve para |
|-------|----------------|
| `TM20` | fila CUPS |
| `Elgin i9` | impressora instalada (no Windows) |
| `192.168.0.10` | TCP JetDirect `:9100` |
| `192.168.0.10:9100` | TCP |
| `printer.local:9100` | TCP |
| `/dev/usb/lp0` | device (precisa existir) |
| `file:/tmp/x.bin` | arquivo de depuração |
| `stdout` ou `-` | stdout (debug) |

Esquemas explícitos (`tcp://…`, `cups:…`, `win:…`, `file:…`) continuam válidos.

Um destino em `/dev` precisa ser um device existente. Se a impressora USB estiver desligada ou desconectada, o `cups-print` sai com `1` e não cria o arquivo. Se uma versão antiga deixou um arquivo comum no lugar (por exemplo, `/dev/usb/lp0`), ele é recusado: apague-o e reconecte a impressora. Fora de `/dev`, o arquivo é criado, o que serve para depuração (`-dest file:/tmp/x.bin`).

### Impressora USB no Windows

Instale a impressora no Windows e passe o nome dela em `-dest`, como aparece em *Impressoras e scanners* (ou no `Get-Printer` do PowerShell):

```bat
cups-print-windows-amd64.exe -template cupom.xml -model generic -dest "Elgin i9"
```

- O cupom vai em modo RAW pelo spooler, sem passar pela formatação do driver. Serve o driver do fabricante ou o *Generic / Text Only*.
- Impressora compartilhada: `-dest "\\PC\Elgin"`. O prefixo `win:` força o uso do nome (`win:Caixa:2`).
- A saída `0` indica que o cupom entrou na fila do Windows. Com a impressora desligada, ele espera na fila e sai quando ela voltar.
- Porta (`COM3`, `USB001`) e caminho (`C:\x`) não são aceitos. No Linux e no macOS, `COM3` continua valendo como nome de fila CUPS.

Configuração de ambiente (`.env`) fica no serviço que chama o `cups-printer`, não neste módulo.

## Biblioteca

```go
import (
    "context"
    "cups-printer/job"
    "cups-printer/printer"
)

err := printer.Print(context.Background(), job.Job{
    XML:    xmlBytes,
    Model:  "generic",
    Dest:   "192.168.0.10", // bare IP → TCP :9100
    Beep:   1,
    Drawer: true,
    Cut:    true,
    Feed:   3,
    Assets: "/path/to/assets",
})
```

Quando `Print` falha, `transport.MaybeSent(err)` diz se a impressora pode ter recebido o cupom. Só tente de novo se for `false`.

O `ctx` é respeitado nos envios TCP, CUPS e Windows: o cancelamento interrompe o envio, e o prazo, quando existe, substitui o limite padrão de escrita. Cancelar antes do envio dá `MaybeSent == false`; depois que ele começa, `true`.

## Novos modelos

Adicione um arquivo em `cups-drivers/models/` — o printer só precisa receber `-model <id>`.
