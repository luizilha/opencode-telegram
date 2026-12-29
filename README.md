# opencode-telegram

Ponte entre o Telegram e o OpenCode: converse com o OpenCode pelo Telegram,
gerencie sessões, modelos e diretórios, receba diffs e anexos e controle o Git
localmente — tudo usando um único binário em Go, sem dependências externas.

## O que dá para fazer

- Conversar com o OpenCode pelo Telegram, com **uma sessão por chat** e
  processamento concorrente entre chats diferentes.
- Enviar fotos, documentos, áudios e vozes como anexos para o OpenCode.
- Receber respostas formatadas em HTML do Telegram, com diffs e arquivos
  gerados anexados automaticamente.
- Escolher modelo e agente do OpenCode por chat.
- Navegar por diretórios e alternar entre sessões/abas abertas.
- Cancelar uma execução em andamento com `/stop`.
- Consultar o uso do plano OpenCode Go (5 horas, semanal e mensal).
- **Controlar o Git local sem gastar tokens do modelo** com `/git`.

## Comandos no Telegram

| Comando | Ação |
|---|---|
| `/help` | mostra a ajuda |
| `/tab` | lista sessões/abas abertas |
| `/tab <n>` | continua na sessão `n` |
| `/tab new` ou `/new` | começa uma sessão nova |
| `/status` | mostra sessão atual, modelo, agente e diretório |
| `/model` | mostra o modelo atual |
| `/model <provedor/modelo>` | troca o modelo pelo ID exato |
| `/model <texto>` | busca modelos por termos (ex: `/model deepseek pro`) |
| `/model list` | lista modelos disponíveis |
| `/agents` | lista agentes primários (`build`, `plan`, …) |
| `/agents <n\|id\|default>` | troca o agente |
| `/cwd [caminho]` | mostra/troca o diretório de trabalho |
| `/ls [caminho]` | lista subdiretórios |
| `/cd <n\|..\|caminho>` | entra em um diretório |
| `/usage` | uso do plano OpenCode Go (5h, semanal, mensal) |
| `/stop` | cancela a execução em andamento |
| `/git status` | estado do repositório com destaque para arquivos |
| `/git diff [--staged] [--stat] [caminho]` | diferenças, uma mensagem por arquivo |
| `/git log [n]` | últimos commits (padrão 10) |
| `/git show [ref]` | detalhes de um commit |
| `/git branch` | lista branches locais |
| `/git switch <branch>` | troca de branch |
| `/git add <caminho\|.>` | prepara arquivos (também `all`/`-A`) |
| `/git commit <mensagem>` | faz commit do que está preparado |
| `/git help` | ajuda do `/git` |

Todos os comandos acima são executados localmente e **não consomem tokens do
modelo**. Apenas mensagens comuns (e `/comandos` desconhecidos) são enviadas ao
OpenCode.

As respostas do OpenCode são convertidas de Markdown para HTML do Telegram
(negrito, itálico, código, links, citações, listas); tabelas viram tabela em
monoespaçado ou cartões com cabeçalhos destacados.

## Requisitos

- Go 1.27+ para compilar (instalado via asdf: `asdf set golang 1.27.5`)
- O binário do OpenCode em `~/.opencode/bin/opencode`
- Um bot do Telegram e sua configuração em
  `~/.config/opencode-telegram/config.json`

## Criar o bot e restringir ao seu usuário

Para segurança, crie seu próprio bot e configure o bot para aceitar **somente a
sua conta**.

1. No Telegram, fale com o **@BotFather** e envie `/newbot`.
2. Escolha um nome e um username para o bot.
3. Copie o **token** gerado pelo BotFather (formato `123456:ABC...`).
4. Descubra seu **ID numérico do Telegram** falando com o **@userinfobot** (ou
   outro bot de ID). Use o número, não o `@username`.
5. Crie o diretório de configuração com permissões restritas:

```sh
mkdir -p ~/.config/opencode-telegram
chmod 700 ~/.config/opencode-telegram
```

Conteúdo de `~/.config/opencode-telegram/config.json`:

```json
{
  "token": "SEU_TOKEN_DO_BOTFATHER",
  "allowedUsers": ["SEU_ID_NUMERICO"],
  "cwd": "/home/seu-usuario/projetos"
}
```

Depois proteja o arquivo:

```sh
chmod 600 ~/.config/opencode-telegram/config.json
```

`allowedUsers` aceita IDs como strings ou números JSON. **Com a lista vazia, o
bloqueio por usuário não é aplicado.** Preencha com o seu ID antes de iniciar o
bot; qualquer outra conta receberá uma mensagem de não autorizado.

Campos opcionais e padrões:

| Campo | Padrão |
|---|---|
| `opencodeBin` | `~/.opencode/bin/opencode` |
| `cwd` | diretório home do usuário |
| `model` / `agent` | padrões do OpenCode |
| `statePath` | `~/.local/share/opencode-telegram/state.json` |
| `logPath` | `~/.local/share/opencode-telegram/bridge.log` |
| `maxChars` | `3900` |

## Build e execução

```sh
make build          # gera ./opencode-telegram
# ou
go build -trimpath -ldflags "-s -w" -o opencode-telegram ./cmd/opencode-telegram

./opencode-telegram
# ou
make run
```

O binário lê a configuração de `~/.config/opencode-telegram/config.json`, o
estado de `~/.local/share/opencode-telegram/state.json` e grava logs em
`~/.local/share/opencode-telegram/bridge.log`.

## Variáveis de ambiente

- `OPENCODE_TELEGRAM_CONFIG` — caminho alternativo da configuração.
- `OPENCODE_TELEGRAM_NO_POLL=1` — não inicia o loop de polling (útil em testes).

## Segurança

- Nunca publique o `config.json`: ele contém o token do bot e os IDs
  autorizados.
- Mantenha `allowedUsers` sempre preenchida com o seu ID e nunca compartilhe o
  token do BotFather. Se o token vazar, revogue-o no @BotFather com `/revoke`.
- O OpenCode é executado com `--auto`, permitindo ações auto-aprovadas na
  máquina (incluindo alterar arquivos e executar comandos). Use o bot somente em
  um ambiente adequado a esse nível de acesso.
- Estado, logs e uploads podem conter informações sensíveis; mantenha-os
  locais, com permissões restritivas (`0600` para arquivos e `0700` para
  diretórios).

## Arquitetura

```text
cmd/opencode-telegram   inicialização, dependências, sinais e encerramento
internal/bridge         núcleo, comandos, sessões, estado e caches por chat
internal/telegram       cliente HTTP, mensagens, arquivos e Markdown → HTML
internal/opencode       CLI, eventos, sessões, modelos, agentes e uso do plano
```

`bridge` coordena os dois clientes. Os pacotes `telegram` e `opencode` são
independentes entre si e não acessam o estado dos chats diretamente.

## Testes e verificação

```sh
go test ./...
go test -race ./...
go vet ./...
```

Os testes usam arquivos temporários, funções puras e `httptest`; não precisam de
um bot real nem de credenciais do OpenCode.
