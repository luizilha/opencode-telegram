# AGENTS.md

## Escopo

Este arquivo orienta contribuições em todo o repositório. Não há outros
`AGENTS.md` com escopo mais específico.

## Visão geral

`opencode-telegram` é uma ponte entre o Telegram e o OpenCode. O processo recebe
mensagens por *long polling*, executa comandos administrativos localmente ou
envia prompts ao CLI do OpenCode e devolve textos, estados de ferramentas, diffs
e anexos ao Telegram.

Características principais:

- Módulo Go `opencode-telegram`, Go 1.27 e somente biblioteca padrão.
- `.tool-versions` fixa Go 1.27.5 para asdf.
- Executável único, inicializado em `cmd/opencode-telegram`.
- Código privado dividido em `internal/bridge`, `internal/telegram` e
  `internal/opencode`.
- Uma sessão OpenCode por chat, com modelo, agente e diretório configuráveis.
- Estado persistido em JSON e processamento concorrente por goroutines.
- Execução do OpenCode com `opencode run --format json --auto`.

> **Atenção:** `--auto` permite execução auto-aprovada pelo OpenCode. Alterações
> nesse fluxo podem afetar arquivos e processos da máquina do usuário. Preserve
> os controles de autorização e revise mudanças de segurança com cuidado.

## Arquitetura e dependências

```text
cmd/opencode-telegram
          │ composição das dependências
          ▼
   internal/bridge
       │       │
       ▼       ▼
 telegram   opencode
```

Regras importantes:

- `cmd/opencode-telegram` inicializa configuração, logger, estado, clientes,
  sinais e encerramento. Não coloque regras de negócio nesse pacote.
- `bridge` é o núcleo da aplicação e pode importar `telegram` e `opencode`.
- `telegram` e `opencode` não importam um ao outro nem o `bridge`.
- Os clientes recebem configuração por structs e não acessam variáveis globais da
  aplicação.
- `bridge.App` consome as interfaces `TelegramClient` e `OpenCodeClient`, o que
  permite substituir os clientes em testes.
- Evite criar pacotes para cada comando. Comandos e regras por chat pertencem ao
  `bridge`, salvo quando uma nova fronteira de dependência justificar outro
  pacote.

## Fluxo principal

```text
Telegram
   │ getUpdates (long polling)
   ▼
bridge.poll
   │ uma goroutine por mensagem
   ▼
bridge.App.handleMessage
   ├── autorização e download de anexos
   ├── handleCommand ──► resposta imediata
   └── bridge.App.runOpencode
           │ resolve sessão/cwd/modelo/agente
           ▼
       opencode.Client.Run
           │ prompt via stdin; arquivos via --file
           │ eventos JSON via stdout
           ▼
       opencode.Event (text/tool/diff)
           │ sendQueue, preservando a ordem
           ▼
       telegram.Client: mensagens, edições, diffs e anexos
```

1. `main` carrega configuração e estado e cria `bridge.App`.
2. `App.Run` executa polling e watchdog até cancelamento ou falha de watchdog.
3. `handleMessage` valida o usuário, reúne texto/legenda e anexos e tenta tratar
   comandos antes de iniciar o OpenCode.
4. `runOpencode` aplica o estado do chat e a invariante sessão/diretório.
5. `opencode.Client.Run` executa o CLI e normaliza seus eventos sem conhecer
   Telegram ou estado persistido.
6. `bot.go` atualiza bolhas, mostra ferramentas, envia diffs e drena a fila antes
   da resposta final.
7. O ID retornado é persistido para a próxima mensagem; imagens e documentos
   existentes são enviados como anexos.

## Organização das pastas e arquivos

### `cmd/opencode-telegram`

| Arquivo | Responsabilidade |
| --- | --- |
| `main.go` | Composição das dependências, configuração de sinais, espera de até 240 segundos no encerramento e código de saída. |

### `internal/bridge`

| Arquivo | Responsabilidade |
| --- | --- |
| `app.go` | `App`, interfaces dos clientes, dependências e helpers compartilhados. |
| `bot.go` | Ajuda, autorização, recepção de arquivos, orquestração das respostas e execução com estado do chat. |
| `poll.go` | Polling, watchdog e despacho concorrente de mensagens. |
| `commands.go` | Roteamento, sessões/abas, `/stop` e navegação por diretórios. |
| `models.go` | Cache, pesquisa e seleção de modelos. |
| `agents.go` | Cache, filtragem e seleção de agentes primários. |
| `usage.go` | Formatação e apresentação de `/usage`. |
| `git.go` | Comandos `/git` locais (allowlist de subcomandos, sem shell) e execução do git no `cwd` do chat. |
| `config.go` | Formato JSON, defaults e carregamento da configuração. |
| `state.go` | `ChatState`, `Store`, snapshots e persistência protegida por mutex. |
| `runtime.go` | Registro sincronizado das funções de cancelamento por chat. |
| `logger.go` | Log em stdout e arquivo com permissões restritivas. |
| `*_test.go` | Testes de comandos, modelos, agentes, uso, configuração e estado. |

### `internal/telegram`

| Arquivo | Responsabilidade |
| --- | --- |
| `client.go` | Configuração do cliente, tipos JSON, chamadas HTTP, `getMe` e `getUpdates`. |
| `messages.go` | Envio/edição de texto e HTML, fallback para texto puro e divisão simples. |
| `files.go` | Uploads, downloads, MIME e envio de diffs. |
| `attachments.go` | Extração de imagens e documentos das respostas. |
| `format.go` | Markdown → HTML do Telegram e divisão sem quebrar entidades HTML. |
| `*_test.go` | Testes do formatador e das chamadas HTTP com `httptest`. |

### `internal/opencode`

| Arquivo | Responsabilidade |
| --- | --- |
| `cli.go` | Configuração do cliente, execução auxiliar do CLI, modelos e agentes. |
| `runner.go` | `opencode run`, cancelamento, parsing e eventos normalizados. |
| `sessions.go` | Diretório de sessões e listagem de sessões ativas/recentes. |
| `usage_client.go` | Credenciais e consulta HTTP ao uso do plano OpenCode Go. |
| `*_test.go` | Testes de eventos e do cliente de uso. |

Arquivos na raiz:

- `Makefile`: build, execução, `go vet` e limpeza.
- `go.mod`: módulo e versão mínima do Go; sem dependências externas.
- `.tool-versions`: versão usada pelo asdf.
- `.gitignore`: ignora o binário, configuração/estado locais, logs e arquivos de ambiente.
- `README.md`: introdução, requisitos, build e uso.
- `opencode-telegram`: binário gerado localmente; não editar manualmente.

## Configuração e arquivos de runtime

A configuração é carregada por `bridge.LoadConfig` e preserva os campos do
`bridge.mjs`:

- `token`: token do bot do Telegram.
- `allowedUsers`: IDs como strings ou números JSON. Lista vazia não aplica o
  bloqueio por lista.
- `opencodeBin`: padrão `~/.opencode/bin/opencode`.
- `cwd`: diretório inicial; padrão `HOME`.
- `model` e `agent`: defaults substituíveis por chat.
- `statePath` e `logPath`: caminhos opcionais de estado e log.
- `maxChars`: divisão das mensagens; padrão `3900`.

Caminhos padrão:

| Recurso | Caminho |
| --- | --- |
| Configuração | `~/.config/opencode-telegram/config.json` |
| Estado | `~/.local/share/opencode-telegram/state.json` |
| Log | `~/.local/share/opencode-telegram/bridge.log` |
| Uploads e diffs temporários | `/tmp/opencode/telegram-uploads` |

`OPENCODE_TELEGRAM_CONFIG` escolhe outra configuração.
`OPENCODE_TELEGRAM_NO_POLL`, quando não vazia, impede o polling e o bot não
executa seu fluxo normal.

Estado e log podem conter dados sensíveis. Preserve arquivos `0600`, diretórios
`0700`, compatibilidade dos campos JSON e ausência de tokens/prompts em logs e
testes.

## Comandos do Telegram

| Comando | Comportamento |
| --- | --- |
| `/start`, `/help` | Mostra a ajuda. |
| `/new`, `/tab new` | Começa outra sessão na próxima mensagem. |
| `/tab`, `/tab list`, `/tab ls` | Lista sessões recentes. |
| `/tab <n>` | Seleciona uma sessão e adota seu diretório. |
| `/status` | Mostra sessão, modelo, agente e diretório efetivos. |
| `/model` | Mostra o modelo atual. |
| `/model default` | Volta ao padrão global/OpenCode. |
| `/model list` | Lista modelos do CLI. |
| `/model <provedor/modelo>` | Usa o ID diretamente, incluindo `#variant`. |
| `/model <texto>` | Pesquisa por termos; `/model <n>` escolhe um resultado ambíguo. |
| `/agents`, `/agent` | Lista agentes primários visíveis. |
| `/agents <n\|id\|nome>` | Seleciona um agente. |
| `/agents default`, `/agents reset` | Volta ao agente padrão. |
| `/cwd [caminho]` | Mostra ou troca o diretório, limpando sessão de outro diretório. |
| `/ls [caminho]` | Lista subdiretórios e alimenta o cache de `/cd <n>`. |
| `/cd [n\|..\|caminho]` | Mostra o diretório ou entra em outro. |
| `/stop` | Cancela a execução do chat; o runner envia `SIGTERM`. |
| `/usage` | Mostra uso de 5 horas, semanal e mensal do OpenCode Go. |
| `/git <subcomando>` | Executa git local no diretório do chat sem chamar o OpenCode: `status`, `diff`, `log`, `show`, `branch`, `switch`, `add`, `commit` e `help`. |

O texto de ajuda está em `internal/bridge/bot.go`; o roteamento está em
`commands.go`. Ao mudar comandos, atualize também esta tabela e `README.md`.

Todos os comandos tratados em `handleCommand` são locais e não gastam tokens do
modelo; apenas mensagens comuns e `/comandos` desconhecidos caem em
`runOpencode`.

## Estado e concorrência

- `Store` protege o mapa de chats com seu próprio mutex. Use `Snapshot` para
  leitura e `Mutate` para alterar/persistir; não exponha ponteiros internos.
- `saveLocked` pressupõe que o mutex da `Store` esteja bloqueado.
- `ProcessRegistry` guarda `context.CancelFunc` por chat. O runner converte o
  cancelamento em `SIGTERM`; chats diferentes podem executar em paralelo.
- A lógica prevê uma execução por chat. Preserve a verificação e a limpeza do
  registro ao alterar o fluxo.
- `lastOK` é atômico. O watchdog cancela o polling após dez minutos sem uma
  resposta bem-sucedida do Telegram para permitir reinício pelo supervisor.
- O `main` aguarda execuções ativas por até 240 segundos após `SIGINT`/`SIGTERM`.
- Caches de modelos, agentes, abas e diretórios pertencem à `App` e possuem
  mutexes. Não os transforme novamente em globais.
- Cada execução cria uma `sendQueue`; `wait` fecha e drena a fila antes do envio
  final. Não enfileire eventos depois disso.
- `SessionCwd` registra o diretório da sessão. Não reutilize uma sessão em outro
  `cwd` sem passar pela verificação do `bridge`.
- `opencode.Client.runCLI` usa o `cwd` global; `Run` usa `RunOptions.Cwd`, o
  diretório efetivo do chat.

## Build, testes e verificação

```sh
# Formatar os arquivos Go alterados
gofmt -w arquivo.go

# Testes e concorrência
go test ./...
go test -race ./...

# Análise estática
go vet ./...
# ou
make vet

# Build; o caminho do pacote mudou após a modularização
make build
go build -trimpath -ldflags "-s -w" -o opencode-telegram ./cmd/opencode-telegram

# Executar
./opencode-telegram
# ou compilar e executar
make run

# Limpar
make clean
```

Não existe alvo `make test`. `make run` inicia o bot real e precisa de config,
rede, CLI OpenCode e credenciais válidas.

### Convenções de testes

- Mantenha `*_test.go` ao lado da implementação e no mesmo pacote.
- Prefira casos de tabela para funções puras e `t.Setenv` para ambiente.
- Use `t.TempDir` para estado/configuração e `httptest` para APIs HTTP.
- Testes unitários não devem depender de bot real, OpenCode instalado ou
  credenciais do usuário.
- Testes de tempo devem receber `now`, como em `usage_test.go`.
- Evite `t.Parallel` quando o teste alterar ambiente ou outro recurso global do
  processo de testes.
- Ainda não há suíte ponta a ponta com o bot real; descreva validação manual para
  mudanças em polling, subprocessos ou comportamento externo.

## Convenções de alteração

- Preserve a biblioteca padrão; novas dependências exigem justificativa.
- Mantenha as fronteiras de importação e passe dependências explicitamente.
- Use `gofmt`, mensagens úteis e português nas respostas do bot.
- Preserve timeouts, fechamento de pipes/respostas HTTP e limpeza de processos.
- Não registre tokens, credenciais ou prompts em logs/testes.
- Não edite nem versione o binário gerado.
- Atualize `README.md` e este arquivo ao mudar arquitetura, comandos, build,
  configuração, caminhos persistidos ou fluxo principal.

## Checklist

1. Formatar os arquivos Go alterados.
2. Executar `go test ./...` e `go vet ./...`; usar `go test -race ./...` em
   mudanças de goroutines, estado compartilhado ou subprocessos.
3. Adicionar/ajustar testes de regras, parsing e clientes externos.
4. Conferir autorização, permissões e ausência de segredos nos logs.
5. Atualizar a documentação e informar validações não executadas, com o motivo.
