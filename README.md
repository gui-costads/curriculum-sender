# curriculum-sender

[![CI](https://github.com/gui-costads/curriculum-sender/actions/workflows/ci.yml/badge.svg)](https://github.com/gui-costads/curriculum-sender/actions/workflows/ci.yml)

Cole o link de uma vaga e receba o **seu currículo ajustado para ela**, pronto
para salvar em PDF. O ajuste é feito pelo Claude (Anthropic) e **nunca inventa**:
só reorganiza, filtra e reescreve o que você mesmo escreveu no seu currículo base.

Projeto pessoal, open source e **self-hosted**: cada instalação atende uma
pessoa, roda na sua máquina e usa a sua própria chave da API da Anthropic. Não
há login nem multiusuário ([ADR 0001](docs/adr/0001-single-user-self-hosted.md)).

## O que ele faz

1. **Currículo base:** importe seus currículos em PDF/DOCX (até 5 de uma vez; o
   Claude junta tudo num rascunho), revise no editor e salve. Cada vez que você
   salva nasce uma versão nova; as antigas ficam guardadas.
2. **Nova vaga:** cole o link. Se o site não deixar ler (login, página montada
   por JavaScript), cole o texto da vaga.
3. **Currículo ajustado:** o Claude escreve a versão para a vaga, no idioma da
   vaga. Na tela você compara cada frase com a original.
4. **PDF:** "Baixar PDF" abre uma página só com o currículo, em uma coluna e
   texto selecionável (o que os sistemas de triagem leem melhor). Escolha
   "Salvar como PDF" na janela de impressão.

Tudo fica salvo no seu PostgreSQL: o histórico de vagas e cada currículo gerado.

### A garantia de "nunca inventa"

Não depende só de pedir ao Claude. O resultado é conferido em Go antes de ser
salvo, e é **recusado** se tiver:

- experiência, empresa, cargo, data, formação, certificação ou idioma que não
  existe no seu base (ou um nível de idioma maior);
- número, percentual ou valor que não estava no texto original
  ("aumentei vendas" nunca vira "aumentei vendas em 40%");
- skill escrita diferente do base (sem sinônimos);
- termo técnico, link ou e-mail que veio da vaga e não do seu currículo — o
  texto da vaga é de terceiros e pode trazer instruções escondidas
  (*prompt injection*).

Se houver violação, o Claude tenta mais uma vez sabendo o que errou; se falhar
de novo, nada é salvo e a tela lista os problemas. O que não dá para conferir
automaticamente (o sentido de uma frase reescrita) fica com a sua revisão.
As regras completas estão no [CLAUDE.md](CLAUDE.md#regra-inegociável-o-ajuste-nunca-inventa).

## Requisitos

| | Versão | Para quê |
|---|---|---|
| [Go](https://go.dev/dl/) | 1.26+ (o próprio `go` baixa a 1.26.12, com correções de segurança) | API |
| [Node.js](https://nodejs.org/) | 24.15+ (ou 22.22.3+) | front (Angular 22) |
| [PostgreSQL](https://www.postgresql.org/download/) | qualquer versão suportada | dados |
| Conta na [Claude Platform](https://platform.claude.com) | com créditos | o ajuste e a importação |

**Custo:** a API da Anthropic é cobrada por uso, em créditos próprios — a
assinatura do Claude (Pro/Max) **não** cobre a API. Cada vaga e cada importação
é uma chamada. Use uma chave só para este projeto e defina um **limite de
gasto** no Console. O modelo padrão é o `claude-opus-5-5`; o `claude-haiku-5-5`
sai bem mais barato (veja `ANTHROPIC_MODEL` abaixo e os
[preços](https://platform.claude.com/docs/en/about-claude/pricing)).

## Instalação

### 1. Banco de dados

Crie um usuário e dois bancos (o de teste é apagado pelos testes de integração):

```sql
CREATE USER curriculum_sender WITH PASSWORD 'troque-esta-senha';
CREATE DATABASE curriculum_sender OWNER curriculum_sender;
CREATE DATABASE curriculum_sender_test OWNER curriculum_sender;
```

As tabelas são criadas sozinhas quando a API sobe (migrations embutidas no binário).

Use sempre esse usuário comum no `DATABASE_URL`, nunca o `postgres`: um superusuário
ignora a proteção que separa os dados de cada pessoa, e a API se recusa a subir com ele.

### 2. Configuração

```powershell
cd curriculum-sender-api
Copy-Item .env.example .env     # Linux/macOS: cp .env.example .env
```

Edite o `.env` (ele é ignorado pelo git — nunca o commite):

| Variável | O que é |
|---|---|
| `DATABASE_URL` | conexão com o banco principal (troque `CHANGE_ME` pela senha) |
| `DATABASE_URL_TEST` | conexão com o banco de teste |
| `MIGRATE_AFTER_BACKUP` | vazio. Só quando a API pedir um backup antes de atualizar o banco (veja "Backup") |
| `HTTP_PORT` | porta da API (padrão `8080`; o front espera `8080`, veja `curriculum-sender-front/proxy.conf.json`) |
| `HTTP_HOST` | vazio = só esta máquina (`127.0.0.1`). Leia "Segurança" antes de mudar |
| `HTTP_ALLOWED_HOSTS` | nomes extras aceitos quando você expõe a API de propósito |
| `ANTHROPIC_API_KEY` | sua chave — ou deixe vazio e use `ant auth login` (abaixo) |
| `ANTHROPIC_MODEL` | opcional: `claude-opus-5-5` (padrão), `claude-sonnet-5-5`, `claude-haiku-5-5` |

**Credencial do Claude, sem colar chave:** instale a CLI `ant` da Anthropic e
rode `ant auth login` uma vez (login pelo navegador numa conta da Claude
Platform, que é separada da conta do claude.ai). O SDK usado pela API lê esse
login sozinho. A alternativa é criar uma chave no Console e pôr em
`ANTHROPIC_API_KEY`.

Para conferir sem gastar nada, com a API rodando, abra
`http://127.0.0.1:8080/api/llm/status`: `{"status":"ok"}` quer dizer que a chave
foi aceita e o modelo existe (a tela **Nova vaga** faz essa conferência sozinha
e avisa se algo estiver errado). Crédito só aparece ao gerar um currículo.

### 3. Rodar a API

O Go não lê o `.env` sozinho. Carregue-o no terminal e suba a API:

```powershell
cd curriculum-sender-api
Get-Content .env | Where-Object { $_ -match '^\s*[^#\s].*=' } | ForEach-Object { $k, $v = $_ -split '=', 2; Set-Item "env:$($k.Trim())" $v.Trim() }
go run ./cmd/api
```

Linux/macOS:

```sh
cd curriculum-sender-api
set -a; . ./.env; set +a
go run ./cmd/api
```

Ela responde em `http://127.0.0.1:8080`.

### 4. Rodar o front

Em outro terminal:

```powershell
cd curriculum-sender-front
npm ci
npx ng serve
```

Abra **http://localhost:4200**. Comece por **Currículo** (importe ou preencha e
salve), depois **Nova vaga**.

**Para o dia a dia, sem o `ng serve`:** a API serve o próprio front, embutido no
binário. Gere o build uma vez (e de novo quando atualizar o projeto):

```powershell
cd curriculum-sender-front
npm run build:api
```

Depois é só subir a API (passo 3) e abrir **http://localhost:8080**.

## Backup

Tudo (as versões do currículo, as vagas e os currículos ajustados) vive só no
Postgres desta máquina: um disco perdido leva o histórico junto. O backup é o
`pg_dump` do próprio Postgres, que guarda o banco inteiro num arquivo e restaura
com `pg_restore`.

No Windows, as ferramentas ficam fora do PATH, em
`C:\Program Files\PostgreSQL\18\bin` (troque o `18` pela sua versão). O backup é feito
com o usuário `postgres` (ele pede a senha escolhida na instalação do PostgreSQL),
porque o usuário da API não pode ler os dados de todas as pessoas de uma vez:

```powershell
& "C:\Program Files\PostgreSQL\18\bin\pg_dump.exe" --host=localhost --username=postgres --format=custom --file="$HOME\curriculum-sender-$(Get-Date -Format yyyy-MM-dd).dump" curriculum_sender
```

**A API pediu um backup e não subiu?** Uma atualização vai alterar os dados que já
existem. Faça o backup acima, ponha em `MIGRATE_AFTER_BACKUP` o nome da migration que
aparece na mensagem (ex.: `0010_owners.sql`), suba a API uma vez e apague o valor.

Para **restaurar** (numa máquina nova, por exemplo): crie o usuário e o banco como
em "Banco de dados", carregue o `.env`, **pare a API** e rode (com o nome do seu
arquivo):

```powershell
& "C:\Program Files\PostgreSQL\18\bin\pg_restore.exe" --clean --if-exists --no-owner --dbname=$env:DATABASE_URL "$HOME\curriculum-sender-2026-12-21.dump"
```

`--clean` **substitui** o que estiver no banco pelo conteúdo do backup. Na dúvida,
restaure primeiro no banco de teste (`--dbname=$env:DATABASE_URL_TEST`) e confira.
Linux/macOS: os mesmos comandos sem o caminho (`pg_dump` e `pg_restore` já estão
no PATH), com `"$DATABASE_URL"`.

**O arquivo tem o seu currículo:** guarde-o fora desta pasta (num disco externo ou
numa nuvem com senha forte, de preferência criptografado). O `.gitignore` recusa
`*.dump`, para ele não ir parar no GitHub por engano. A chave da Anthropic não está
no backup: ela fica só no `.env`.

## Segurança

Não há login: **quem alcança a API age como você** (lê seu currículo, gasta seus
créditos). Por isso, por padrão:

- a API só escuta em `127.0.0.1` (esta máquina). Expor na rede (`HTTP_HOST=0.0.0.0`)
  é escolha sua, gera um aviso no log e exige proteger o acesso por fora (VPN,
  proxy com autenticação);
- outras páginas abertas no seu navegador não conseguem usar a API (proteção
  contra CSRF e *DNS rebinding*);
- o leitor de vagas não acessa endereços da sua rede local (proteção contra SSRF);
- a chave só é enviada para `https://api.anthropic.com`, mesmo que alguém defina
  `ANTHROPIC_BASE_URL`;
- os arquivos importados não são guardados; só o currículo que você revisou e salvou.

Detalhes e as decisões por trás de cada item: [CLAUDE.md → Segurança](CLAUDE.md#segurança).

Achou uma falha? Avise em particular, como explica o [SECURITY.md](SECURITY.md) — nunca numa issue pública.

## Testes

```powershell
cd curriculum-sender-api
go test ./...                       # unitários
sh scripts/test.sh integration      # + integração (usa DATABASE_URL_TEST)
```

```powershell
cd curriculum-sender-front
npx ng test --watch=false
```

`sh scripts/test.sh llm` chama a API real do Claude e **gasta créditos** — só
rode se quiser conferir sua credencial.

**Windows com Smart App Control:** o Windows bloqueia os executáveis de teste
que o Go compila. Rode os testes Go pelo WSL:
`wsl --cd <pasta>\curriculum-sender-api sh scripts/test.sh` (detalhes no
[CLAUDE.md](CLAUDE.md#comandos)).

## Estrutura

```
curriculum-sender-api/     API REST em Go (DDD + arquitetura hexagonal)
curriculum-sender-front/   front em Angular 22
docs/adr/                  decisões de arquitetura
GLOSSARY.md                termos do domínio (Resume, ResumeVersion, TailoredResume, Fabrication...)
CLAUDE.md                  regras, arquitetura, API, decisões e estado do projeto
```

O projeto também é um laboratório de estudo de Go, Angular, DDD e TDD: todo
código de produção nasce de um teste, e o [CLAUDE.md](CLAUDE.md) explica o
porquê de cada escolha. O que já foi feito, o que falta e as próximas ideias
estão em [CLAUDE.md → Estado do projeto](CLAUDE.md#estado-do-projeto).

## Licença

[MIT](LICENSE): use, altere e distribua à vontade, mantendo o aviso de copyright.
O software vem sem garantia — inclusive sobre o conteúdo dos currículos gerados,
que você revisa antes de enviar.
