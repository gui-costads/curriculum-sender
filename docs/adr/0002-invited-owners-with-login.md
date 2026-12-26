# Vários Owners por instalação, com login e contas por convite

Uma instalação passa a atender um pequeno grupo de pessoas conhecidas, cada uma com o próprio
currículo, vagas e gastos. Por isso haverá login, contas criadas só por convite e todo dado com um
**Owner**; ninguém lê os dados de outro pela aplicação, nem quem administra as contas. O projeto
continua open source e self-hosted.

Esta decisão substitui a ADR 0001, que é apagada quando o login entrar no código: até lá a API
continua sem autenticação e as regras da 0001 valem.

## Considered Options

- **Um Owner por instalação, sem login (ADR 0001):** era o desenho anterior, mais simples. Deixado porque não permite que mais de uma pessoa use a mesma instalação sem ver os dados das outras.
- **Cadastro aberto:** recusado. Exigiria confirmação de e-mail, defesa contra cadastros falsos e tratar dados de desconhecidos, que ainda gastariam o crédito do Claude.
- **JobPosting compartilhada entre Owners:** recusada. O mesmo link enviado por duas pessoas revelaria a uma que a outra se candidatou; cada Owner tem a sua JobPosting.

## Consequences

- O login é projetado para uma instalação na internet com HTTPS, mas `127.0.0.1` continua o padrão. Publicar é uma etapa separada, depois de o login ser revisado.
- As tabelas ganham o Owner. A numeração das ResumeVersions e a unicidade do link da vaga passam a ser por Owner.
- Os dados existentes vão para a primeira conta, com backup obrigatório antes da migração.
- Todos usam a chave do Claude da instalação, com um limite mensal por Owner conferido antes de cada chamada. O gasto deixa de ser só informativo; o limite do Console continua sendo a trava final.
- Um Owner pode excluir a própria conta com todos os seus dados. É a única exceção à regra de que ResumeVersions nunca são apagadas.
- Quem tem acesso direto ao banco ou ao servidor ainda consegue ler tudo: o isolamento é da aplicação.
