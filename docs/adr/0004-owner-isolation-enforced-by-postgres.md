# Isolamento entre Owners também no PostgreSQL

Uma única consulta que esqueça de filtrar pelo **Owner** mostraria o currículo de outra pessoa. Por
isso o isolamento tem duas barreiras: no Go, toda consulta exige o Owner; no PostgreSQL,
*Row-Level Security* esconde as linhas dos outros, e sem um Owner definido nenhuma linha aparece.

## Considered Options

- **Só o filtro no Go, com testes:** mais simples, mas uma rota nova sem teste falharia expondo dados. Com o banco também conferindo, ela falha sem mostrar nada.
- **Um banco ou schema por Owner:** recusado. Multiplica migrations e backups para um grupo pequeno.

## Consequences

- Cada operação roda numa transação que informa o Owner ao banco, porque as conexões do pool são compartilhadas.
- Superusuários e papéis com `BYPASSRLS` ignoram essas regras: a API se recusa a subir com um deles, e as tabelas usam `FORCE ROW LEVEL SECURITY` para valer também para o dono delas.
- Dado de outro Owner responde `404`, como se não existisse.
