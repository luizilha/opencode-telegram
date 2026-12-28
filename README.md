# opencode-telegram (port Go)

Ponte Telegram ↔ OpenCode, reescrita em Go a partir do `bridge.mjs` original.

Recebe mensagens do Telegram e encaminha para `opencode run`, mantendo **uma
sessão do OpenCode por chat**. Sem dependências externas (só a stdlib).

## Requisitos

- Go 1.27+ (instalado via asdf: `asdf set golang 1.27.5`)
- O binário do OpenCode em `~/.opencode/bin/opencode`
- Config em `~/.config/opencode-telegram/config.json` (mesma do `.mjs`)

## Build

```sh
make build          # gera ./opencode-telegram
# ou
go build -trimpath -ldflags "-s -w" -o opencode-telegram ./cmd/opencode-telegram
```

## Rodar

```sh
./opencode-telegram
```

O binário é um *drop-in* do `bridge.mjs`: lê a mesma config, o mesmo estado
(`~/.local/share/opencode-telegram/state.json`) e o mesmo log
(`~/.local/share/opencode-telegram/bridge.log`).

## Arquitetura

```text
cmd/opencode-telegram   inicialização, dependências, sinais e encerramento
internal/bridge         núcleo, comandos, sessões, estado e caches por chat
internal/telegram       cliente HTTP, mensagens, arquivos e Markdown → HTML
internal/opencode       CLI, eventos, sessões, modelos, agentes e uso do plano
```

`bridge` coordena os dois clientes. Os pacotes `telegram` e `opencode` são
independentes entre si e não acessam o estado dos chats diretamente.

## Comandos no Telegram

| Comando | Ação |
|---|---|
| `/help` | ajuda |
| `/tab` | lista sessões/abas abertas |
| `/tab <n>` | continua na sessão `n` |
| `/tab new` ou `/new` | sessão nova |
| `/status` | sessão atual, modelo, agente e diretório |
| `/model` | mostra o modelo atual |
| `/model <provedor/modelo>` | troca o modelo pelo ID exato |
| `/model <texto>` | busca por termos (ex: `/model deepseek pro`) |
| `/model list` | lista modelos disponíveis |
| `/agents` | lista agentes primários (`build`, `plan`, …) |
| `/agents <n\|id\|default>` | troca o agente |
| `/cwd [caminho]` | mostra/troca o diretório de trabalho |
| `/ls [caminho]` | lista subdiretórios |
| `/cd <n\|..\|caminho>` | entra em um diretório |
| `/usage` | uso do plano OpenCode Go (5h, semanal, mensal) |
| `/stop` | cancela a execução em andamento |

As respostas do OpenCode são convertidas de Markdown para HTML do Telegram
(negrito, itálico, código, links, citações, listas); tabelas viram tabela em
monoespaçado ou cartões com cabeçalhos destacados.

## Variáveis de ambiente

- `OPENCODE_TELEGRAM_CONFIG` — caminho alternativo da config.
- `OPENCODE_TELEGRAM_NO_POLL=1` — não inicia o loop de polling (útil em testes).

## Segurança

- Nunca publique o `config.json` real: ele contém o token do bot e os IDs da
  lista de autorização.
- Se `allowedUsers` estiver vazia, o bloqueio por lista não é aplicado. Configure
  os IDs autorizados antes de expor o bot.
- O OpenCode é executado com `--auto`, permitindo ações auto-aprovadas na
  máquina. Use o bot somente em um ambiente adequado a esse nível de acesso.
- Estado, logs e uploads podem conter informações sensíveis e devem permanecer
  locais, com permissões restritivas.

## Testes e verificação

```sh
go test ./...
go test -race ./...
go vet ./...
```

Os testes usam arquivos temporários, funções puras e `httptest`; não precisam de
um bot real nem de credenciais do OpenCode.

## Diferenças em relação ao `.mjs`

- Binário estático, sem runtime Node.
- Concorrência por goroutines/channels (a fila de envios vira um channel).
- Types seguros para config, estado e eventos do OpenCode.
