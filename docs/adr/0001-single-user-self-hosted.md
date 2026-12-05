# Instalação de usuário único, self-hosted, sem autenticação

O projeto é open source: cada pessoa clona o repositório, coloca o próprio currículo e roda
localmente ou no próprio servidor. Por isso cada instalação atende exatamente um **Owner**, e
não há login, contas nem separação de dados por usuário. Isso mantém o domínio e o banco simples
(YAGNI) para o uso real, que é pessoal.

## Consequences

- Expor a API publicamente na internet sem proteção na frente (VPN, proxy com autenticação, rede privada) deixa currículo e vagas acessíveis a qualquer um. A documentação de deploy deve avisar isso.
- Virar um serviço multiusuário exigiria introduzir `Owner` como entidade, chaves estrangeiras em todas as tabelas e autenticação: uma decisão nova, com ADR próprio.
