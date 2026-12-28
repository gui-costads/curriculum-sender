# Política de segurança

*In English: please report vulnerabilities privately through GitHub's
"Report a vulnerability" button (Security tab), never in a public issue.*

O curriculum-sender guarda dados pessoais (o currículo, as vagas) e usa uma chave
paga da Anthropic. Uma falha publicada antes da correção expõe todo mundo que usa o
projeto, por isso o aviso é feito **em particular**.

## Como avisar

1. Abra a aba **Security** do repositório e clique em **Report a vulnerability**
   (o *private vulnerability reporting* do GitHub). Só você e o mantenedor veem a
   conversa.
2. **Não abra uma issue, um pull request ou uma discussão pública** sobre a falha.

Inclua, se puder:

- o que a falha permite (ler o currículo, gastar a chave, executar código...);
- os passos para reproduzir, numa instalação sua;
- a versão (o commit) e o sistema em que testou;
- uma ideia de correção, se tiver.

**Não envie dados reais** — currículo, chave da Anthropic, `.env`. Use dados
fictícios no exemplo.

## O que esperar

É um projeto pessoal, mantido no tempo livre. A intenção é:

- responder ao aviso em até **7 dias**;
- combinar com você o prazo da correção e da publicação;
- dar o crédito na correção, se você quiser.

Só a versão mais recente da branch `main` recebe correções.

## O que conta como falha

O modelo de ameaça está em [CLAUDE.md → Segurança](CLAUDE.md#segurança). Em
resumo, cada pessoa só alcança os próprios dados, depois de entrar, e a API não é
para ficar exposta sem HTTPS. São falhas, por exemplo:

- ler ou alterar os dados de outra pessoa, ou qualquer dado sem entrar;
- entrar sem a senha ou sem o segundo fator, criar conta sem convite ou continuar conectado depois de sair
  ou de a conta ser desativada;
- trocar a senha ou o segundo fator, ou excluir uma conta, só com uma sessão aberta; ou sobrar
  no banco algum dado de quem excluiu a conta (backups antigos à parte);
- fazer a API acreditar num endereço inventado (`X-Forwarded-For`) sem vir de um proxy em
  `TRUSTED_PROXY`, ou impedir os outros de entrar com poucos pedidos;
- alcançar a API de outra máquina com a configuração padrão (`HTTP_HOST` vazio);
- outra página aberta no navegador conseguir ler ou alterar dados (CSRF, *DNS
  rebinding*);
- o leitor de vagas acessar a rede local ou metadados de nuvem (SSRF);
- a `ANTHROPIC_API_KEY` sair para outro endereço que não `https://api.anthropic.com`,
  ou aparecer em resposta da API ou no front;
- uma vaga (texto de terceiros) fazer o currículo ajustado conter algo que não está
  no currículo base sem a verificação de invenção recusar (*prompt injection*);
- um arquivo importado travar ou derrubar a API (*zip bomb*, arquivo gigante);
- uma dependência com vulnerabilidade conhecida que o código realmente chama.

## O que não conta

- Expor a API de propósito (`HTTP_HOST=0.0.0.0`) sem HTTPS na frente —
  o log avisa e o [guia de publicação](docs/publicar.md) explica.
- Alguém que já controla a máquina do Owner (lê o `.env`, o banco).
- O sentido de uma frase reescrita pelo Claude: a verificação automática cobre
  fatos, números, termos e links; o sentido fica com a revisão do Owner.
- Custo alto por escolha de modelo ou limite de gasto não configurado no Console
  da Anthropic, e a última chamada do mês passar do limite da pessoa. Conseguir
  chamar o Claude depois de atingir o limite, ou gastar o de outra pessoa, conta.
