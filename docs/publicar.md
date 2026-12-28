# Publicar na internet

Este guia coloca o curriculum-sender num servidor seu, com HTTPS, para um pequeno grupo de
convidados. Para usar só na sua máquina, você não precisa dele: siga o [README](../README.md).

> **O que foi conferido.** A API atrás de um proxy HTTPS foi testada com um proxy escrito em Go
> (`cmd/api/proxy_test.go`) e o build para Linux foi feito. O Caddy, o serviço do systemd e os
> comandos do servidor abaixo seguem a documentação oficial, mas **não foram executados** neste
> projeto. Faça a conferência do passo 7 antes de convidar alguém.

## Como fica

```
navegador ──HTTPS──▶ Caddy (80 e 443) ──HTTP, só dentro da máquina──▶ API (127.0.0.1:8080) ──▶ PostgreSQL (localhost)
```

- **Só o proxy fica exposto.** A API fala HTTP puro: aberta direto na internet, as senhas
  passariam legíveis. Por isso ela continua em `127.0.0.1`, e `HTTP_HOST` continua vazio.
- **Por que o Caddy:** ele obtém e renova o certificado sozinho. O nginx também serve, com mais
  configuração (veja o fim da página).

Você precisa de um servidor Linux (os exemplos usam Debian/Ubuntu), um domínio e acesso de
administrador. Troque `cv.exemplo.com` pelo seu domínio em todos os passos.

## 1. Domínio, firewall e servidor

1. Aponte o domínio (registro `A`, e `AAAA` se houver IPv6) para o servidor.
2. Deixe entrar só SSH e web. Libere o SSH **antes** de ligar o firewall, ou você perde o acesso:

   ```sh
   sudo ufw allow OpenSSH
   sudo ufw allow 80/tcp
   sudo ufw allow 443/tcp
   sudo ufw enable
   ```

   Se o provedor também tiver um firewall no painel, repita as mesmas portas lá. As portas 8080
   (API) e 5432 (PostgreSQL) nunca devem aparecer em nenhum dos dois.
3. Entre por SSH com chave, não com senha, e ligue as atualizações automáticas de segurança do
   sistema. Quem entra no servidor lê o banco e a configuração, sem passar pelo login.

## 2. Banco de dados

Instale o PostgreSQL e crie um usuário comum e um banco, com uma senha longa e só deste projeto.
O banco de teste não é necessário no servidor.

```sql
CREATE USER curriculum_sender WITH PASSWORD 'troque-esta-senha';
CREATE DATABASE curriculum_sender OWNER curriculum_sender;
```

Mantenha o PostgreSQL ouvindo só em `localhost` (é o padrão do `listen_addresses`).

## 3. Os programas

Compile na sua máquina: o servidor não precisa de Go nem de Node, e fica com menos coisas para
atualizar. No PowerShell, a partir da raiz do projeto:

```powershell
cd curriculum-sender-front
npm ci
npm run build:api
cd ..\curriculum-sender-api
$env:GOOS = "linux"; $env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"
go build -o ..\publicar\ ./cmd/api ./cmd/accounts
Remove-Item env:GOOS, env:GOARCH, env:CGO_ENABLED
```

Em servidor ARM, use `arm64`. O front vai dentro do `api`. Copie os dois arquivos para o servidor
(por exemplo, com `scp`) e, na pasta em que eles ficaram, instale:

```sh
sudo useradd --system --home-dir /nonexistent --shell /usr/sbin/nologin curriculum-sender
sudo install -d -m 755 /opt/curriculum-sender
sudo install -m 755 api accounts /opt/curriculum-sender/
```

A API roda com esse usuário próprio, que não pode entrar no servidor nem alterar o programa: uma
falha nela não vira controle da máquina.

## 4. Configuração

```sh
sudo install -d -m 700 /etc/curriculum-sender
sudo install -m 600 /dev/null /etc/curriculum-sender/env
sudo nano /etc/curriculum-sender/env
```

```ini
DATABASE_URL=postgres://curriculum_sender:SENHA_DO_BANCO@localhost:5432/curriculum_sender?sslmode=disable
SECOND_FACTOR_KEY=
ANTHROPIC_API_KEY=
ANTHROPIC_MODEL=
HTTP_ALLOWED_HOSTS=cv.exemplo.com
PUBLIC_URL=https://cv.exemplo.com
TRUSTED_PROXY=127.0.0.1
```

- `SECOND_FACTOR_KEY`: crie com `/opt/curriculum-sender/accounts new-key` e guarde uma cópia fora do
  servidor, separada dos backups. Trazendo um banco que já existe, use a **mesma** chave de antes:
  com outra, os segundos fatores não abrem.
- `ANTHROPIC_API_KEY`: uma chave só para este servidor, com limite de gasto no Console da Anthropic.
  O `ant auth login` não serve aqui, porque o usuário do serviço não tem pasta pessoal.
- `HTTP_ALLOWED_HOSTS`: sem o seu domínio, a API responde `403` a tudo.
- `TRUSTED_PROXY`: diz de quem a API aceita o endereço do visitante. Sem ele, todos contam como um
  só, e umas 20 senhas erradas de um estranho fazem todo mundo esperar para entrar. Ponha só o
  endereço do proxy: quem estiver nessa lista pode dizer que é qualquer visitante.
- Se a senha do banco tiver símbolos como `@`, `/` ou `#`, escreva-os codificados na URL (`%40`,
  `%2F`, `%23`).

## 5. O serviço

Crie `/etc/systemd/system/curriculum-sender.service`:

```ini
[Unit]
Description=Curriculum Sender
After=network-online.target postgresql.service
Wants=network-online.target

[Service]
User=curriculum-sender
EnvironmentFile=/etc/curriculum-sender/env
ExecStart=/opt/curriculum-sender/api
Restart=on-failure
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
PrivateDevices=true
CapabilityBoundingSet=

[Install]
WantedBy=multi-user.target
```

As últimas linhas do `[Service]` deixam o disco só para leitura (menos uma pasta temporária
própria) e tiram os privilégios que a API não usa. O systemd lê a configuração como administrador
e a entrega ao programa, então o usuário do serviço não precisa ler o arquivo.

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now curriculum-sender
sudo journalctl -u curriculum-sender -n 30
```

O log deve mostrar `server listening` em `127.0.0.1:8080` e a chave da Anthropic aceita. Se aparecer
`the API is reachable from other machines`, o `HTTP_HOST` foi preenchido: deixe-o vazio.

## 6. HTTPS com o Caddy

Instale pelo [guia oficial](https://caddyserver.com/docs/install) (o pacote já cria o serviço) e
troque o conteúdo de `/etc/caddy/Caddyfile` por:

```
cv.exemplo.com {
	header {
		Strict-Transport-Security max-age=86400
	}
	reverse_proxy 127.0.0.1:8080
}
```

```sh
sudo caddy validate --config /etc/caddy/Caddyfile
sudo systemctl reload caddy
```

- O Caddy cuida do certificado e manda quem chega por HTTP para HTTPS.
- `Strict-Transport-Security` faz o navegador recusar HTTP neste domínio pelo tempo indicado (aqui,
  um dia). Depois de algumas semanas sem problema, aumente para `max-age=31536000` (um ano). Não dá
  para voltar atrás nos navegadores que já visitaram, por isso comece baixo.
- Sem outra configuração, o Caddy ignora o `X-Forwarded-For` que o visitante inventar e informa o
  endereço real.
- **Com uma CDN na frente** (Cloudflare, por exemplo), o Caddy passa a ver o endereço dela, e os
  visitantes voltam a contar juntos. Não use sem configurar os `trusted_proxies` do Caddy.

## 7. Conferir antes de convidar

De **outra** máquina, fora da rede do servidor:

| Teste | Esperado |
|---|---|
| `curl -I http://cv.exemplo.com` | redirecionamento para `https://` |
| `curl -I https://cv.exemplo.com` | `200`, com `strict-transport-security` e `content-security-policy` |
| `curl https://cv.exemplo.com/api/jobs` | `401`, com `signed_out` |
| `curl --max-time 5 http://IP_DO_SERVIDOR:8080` | não conecta |
| `curl --max-time 5 telnet://IP_DO_SERVIDOR:5432` | não conecta |

Depois crie o seu convite. As contas só nascem por este comando, no servidor:

```sh
sudo systemd-run --pipe --wait --quiet -p User=curriculum-sender -p EnvironmentFile=/etc/curriculum-sender/env /opt/curriculum-sender/accounts invite voce@exemplo.com
```

Todos os comandos de conta do README (`recover`, `disable`, `limit`...) funcionam assim, trocando o
final. O link precisa começar com `https://cv.exemplo.com`.

Entre com a conta e abra **Minha conta**: o acesso recente deve mostrar o **seu** endereço de
internet. Se mostrar `127.0.0.1`, o `TRUSTED_PROXY` não está valendo; corrija antes de convidar.

Mande cada convite ou link de recuperação por um canal em que você confia: quem abrir primeiro fica
com ele.

## 8. Manter

- **Backup diário, fora do servidor:** `sudo -u postgres pg_dump --format=custom curriculum_sender > curriculum-sender.dump`.
  O arquivo tem o currículo de todo mundo: criptografe-o e apague os antigos. De tempos em
  tempos, restaure um num banco de teste; um backup que nunca foi restaurado pode não funcionar.
- **Atualizar:** faça o backup, compile de novo (passo 3), reinstale os dois arquivos com o mesmo
  `install` e rode `sudo systemctl restart curriculum-sender`. Quem estiver gerando um currículo na
  hora perde essa geração. As mudanças do banco são aplicadas na subida; se a API pedir um backup, siga o
  README.
- **Correções de segurança:** acompanhe os avisos do Dependabot e atualize também o sistema, o
  PostgreSQL e o Caddy. Uma atualização mesclada no GitHub só vale no servidor depois de recompilar.
- **Suspeita de invasão:** desative a conta (`disable`) e troque a chave da Anthropic no Console. Se
  alguém entrou no servidor, considere expostos o banco, a `SECOND_FACTOR_KEY` e a senha do banco.

## O que continua valendo

- Quem administra o servidor lê os dados de todos. Avise os convidados.
- Rode uma única API: a regra de uma chamada ao Claude por vez e a fila de senhas vivem na memória
  dela.
- Não há proteção contra um ataque de tráfego em massa; isso é papel do provedor.

## Com nginx

O proxy precisa de três ajustes, além do certificado:

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_read_timeout 600s;   # gerar um currículo pode levar minutos
    client_max_body_size 52m;  # importação de até 5 arquivos
}
```

Esta configuração também não foi executada aqui.
