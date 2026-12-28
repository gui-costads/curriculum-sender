# CLAUDE.md — curriculum-sender

## Visão geral

Sistema pessoal que recebe o **link de uma vaga**, extrai a descrição, e gera uma versão do
**currículo base** do usuário ajustada para aquela vaga usando um LLM. Cada vaga enviada e cada
currículo gerado ficam salvos no PostgreSQL para consulta posterior.

É um projeto **open source e self-hosted**: quem clona o repositório coloca o
próprio currículo e roda localmente ou no próprio servidor. Cada instalação atende uma pessoa ou um
pequeno grupo de conhecidos, com login e contas só por convite (ver ADRs 0002 a 0004).

## Propósito de aprendizado

Além de resolver o problema, este projeto é um **laboratório de estudo** de Go, Angular, DDD,
TDD e de tomada de decisões técnicas. Por isso, ao trabalhar aqui:

- **Sempre explique o porquê** de cada escolha: por que esta biblioteca, este padrão, esta estrutura — e qual alternativa foi descartada.
- **Explique o que o código faz** ao introduzir um conceito novo, principalmente idiomas de **Go** (interfaces implícitas, `context`, tratamento de erros com `%w`, goroutines, pacotes `internal/`, build tags...) e de **Angular** (componentes standalone, signals, services, DI, RxJS...).
- Prefira passos pequenos que deixem o raciocínio visível a grandes blocos de código prontos.
- Quando houver um trade-off relevante, apresente as opções antes de decidir; decisões difíceis de reverter viram ADR em `docs/adr/`.
- Funcionalidades marcadas como "estudo futuro" (ex.: processamento assíncrono) não são implementadas até serem pedidas, mas podem ser discutidas.

- **Backend (fase atual):** API REST em Go — pasta `curriculum-sender-api/`
- **Frontend (fase atual):** Angular 22 — pasta `curriculum-sender-front/` (ver seção "Frontend")
- **Monorepo:** um único repositório git com API, front e a documentação compartilhada (CLAUDE.md, GLOSSARY.md, docs/adr/)
- **Banco:** PostgreSQL
- **LLM:** apenas Claude (Anthropic) via SDK oficial `github.com/anthropics/anthropic-sdk-go/v2`, sempre atrás de uma interface (port). Cada instalação usa a própria `ANTHROPIC_API_KEY`. Outro provedor só entra se pedido — seria um novo adapter, sem mexer no domínio.

## Princípios obrigatórios

### TDD
- Todo código de produção nasce de um teste que falhou primeiro: **Red → Green → Refactor**.
- Não escrever código de produção sem um teste que o exija. Ao implementar uma feature, mostre/escreva o teste antes da implementação.
- Testes de domínio e de aplicação são unitários, rápidos e sem I/O (usar fakes das interfaces).
- Testes de infraestrutura (Postgres, HTTP fetch, LLM com servidor falso) são de integração e ficam atrás da build tag `integration`. O teste que chama a **API real do Claude** custa tokens e fica atrás da tag própria `llm` — só roda quando pedido.
- Preferir testes table-driven e o pacote padrão `testing`. Sem frameworks de mock: fakes escritos à mão no pacote de teste.

### DDD
- O domínio é o centro: **não importa nada** de infraestrutura, HTTP, SQL ou SDK de LLM.
- Regras de negócio e invariantes vivem nas entidades/value objects, não nos handlers nem nos repositórios.
- Entidades são criadas por construtores (`NewX(...) (*X, error)`) que validam invariantes; campos não exportados quando a invariante precisa ser protegida.
- Repositórios e serviços externos são **interfaces definidas no domínio/aplicação** e implementadas na infraestrutura.
- Usar a linguagem ubíqua do `GLOSSARY.md` em nomes de tipos, funções, tabelas e rotas.

### DRY
- Extrair duplicação de **conhecimento** (regras, validações, mapeamentos), não de coincidência. Duas linhas parecidas com motivos diferentes para mudar não são duplicação.

### YAGNI
- Implementar só o que a funcionalidade atual precisa. Nada de filas, cache, microserviços ou abstrações "para o futuro" sem pedido explícito.
- Não adicionar dependência externa se a biblioteca padrão resolve.

## Linguagem ubíqua e decisões

- **Termos do domínio:** `GLOSSARY.md` (fonte única — não duplicar definições aqui).
- **Decisões arquiteturais:** `docs/adr/`.
- Ports principais: **JobFetcher** (URL → texto da vaga) e **ResumeTailor** (Resume + vaga → currículo ajustado, implementado com Claude).

### Formato do currículo (decidido)

Resume e TailoredResume usam o **mesmo modelo JSON estruturado** (definido no domínio e
validado na entrada). O ajuste produz um JSON com o mesmo schema do base, o que permite comparar
os dois e renderizar ambos do mesmo jeito no frontend. Armazenado como `jsonb` no Postgres.

```json
{
  "name": "", "headline": "", "summary": "",
  "contact": { "email": "", "phone": "", "location": "", "links": [{ "label": "", "url": "" }] },
  "skills": [""],
  "experiences": [{ "company": "", "role": "", "startDate": "2024-01", "endDate": null, "highlights": [""] }],
  "projects": [{ "name": "", "url": "", "highlights": [""] }],
  "education": [{ "institution": "", "degree": "", "startDate": "", "endDate": "" }],
  "certifications": [{ "name": "", "issuer": "", "date": "" }],
  "languages": [{ "name": "", "level": "" }]
}
```

- Datas no formato `YYYY-MM`; `endDate: null` significa emprego atual.
- Campos obrigatórios mínimos: `name` e ao menos uma `experiences` ou `education`.
- `projects`: o que a pessoa fez fora dos empregos (pessoal, acadêmico, open source); só o `name` é obrigatório, sem datas nem cargo. Versões salvas antes de existir são lidas como lista vazia (sem migration: é `jsonb`).
- Única diferença no TailoredResume: cada highlight vira `{ "text": "...", "source": 0 }`, onde `source` é o índice do highlight original na mesma experiência ou projeto. Índice posicional é seguro porque a ResumeVersion é imutável.
- O LLM recebe e devolve esse schema (saída estruturada / tool use); a resposta é validada pelo domínio antes de salvar.

### Regra inegociável: o ajuste NUNCA inventa

O currículo ajustado só pode conter o que a pessoa escreveu no currículo base. Isso vale para o
prompt do LLM **e** é verificado no domínio — nunca confiar só no prompt.

- **Pode:** reescrever `headline` e `summary`; reordenar e filtrar `skills`; reordenar e reescrever o texto dos `highlights`; omitir highlights irrelevantes para a vaga.
- **Não pode:** criar experiência, empresa, cargo, data, formação, certificação, idioma ou skill que não exista no base; alterar empresa, cargo, datas, formação ou certificações; remover uma experiência inteira; atribuir conquistas, números ou tecnologias que não estejam no texto original.
- O domínio compara a ResumeVersion × TailoredResume e **rejeita** o resultado que tiver Fabrication. Resultado rejeitado não é salvo.

**Verificações de Fabrication (no domínio, com testes):**
1. **Estrutura preservada:** mesmas experiências, projetos (nome e link idênticos, nunca traduzidos), formações e certificações, na mesma ordem, com empresa, instituição, datas e nomes de certificação idênticos. Cargo (`role`) e curso (`degree`) também ficam idênticos, **exceto** quando o idioma da vaga é diferente do base — aí podem ser apenas traduzidos.
2. **Highlights rastreáveis:** cada highlight do ajustado aponta (`source`) para um highlight original da **mesma experiência ou projeto**; sem origem ou origem inexistente → rejeitado.
2. **Números não aparecem do nada:** todo número/percentual/valor no texto de um highlight precisa existir no highlight de origem; em `headline`/`summary`, precisa existir em algum texto da ResumeVersion. ("aumentei vendas" nunca vira "aumentei vendas em 40%".)
3. **Skills por correspondência exata:** toda skill do ajustado está escrita exatamente igual na ResumeVersion. Sem sinônimos e sem tradução — se a pessoa quer "Go" e "Golang", coloca as duas no base.
4. **Tempo de experiência não é calculado:** o LLM não escreve "X anos de experiência" a menos que isso esteja escrito no texto do base (consequência direta da regra 3).
5. **Identidade e idiomas:** nome e contato são copiados sem alteração; cada idioma do ajustado existe no base com o **mesmo nível** (não dá para "subir" de Fluent para Native).
6. **Nada vem da vaga (prompt injection):** a JobDescription é escrita por terceiros e pode trazer instruções escondidas. No texto livre (headline, summary, highlights): links e e-mails só os que existem no base (`ErrLinkNotInResume`); termos técnicos inconfundíveis da vaga (siglas, maiúsculas no meio — AWS, PostgreSQL —, dígitos, símbolos — C#, Node.js) que não existem no base são recusados (`ErrTermNotInResume`); palavras que a vaga escreve com maiúscula no meio da frase (Kotlin) só contam no summary/highlights quando o ajustado também as escreve com maiúscula no meio da frase — assim "desenvolvimento back-end" (palavra do título da vaga) passa e "também escreve Kotlin" não. Em tradução, só os termos inconfundíveis. Limites: tecnologia escrita em minúscula na vaga não é reconhecida; o sentido da frase continua com a revisão do Owner. Implementado em `tailoring/job_terms.go`; `DetectFabrication` recebe o texto da vaga.

Implementado em `internal/domain/tailoring` (`DetectFabrication`): cada violação casa com `tailoring.ErrFabrication` e com o seu tipo (`ErrStructureChanged`, `ErrFactChanged`, `ErrHighlightWithoutSource`, `ErrNumberNotInSource`, `ErrSkillNotInResume`, `ErrLinkNotInResume`, `ErrTermNotInResume`), e a mensagem aponta o campo exato (`experiences[0].highlights[1]: ...`) para servir de feedback ao LLM na nova tentativa.

Limitações conhecidas da regra 3: números escritos por extenso ("dez") não são detectados; `1.200` e `1,200` são tratados como o mesmo número (pt-BR × inglês); anos que só aparecem nas datas não contam como texto (o LLM não pode escrever "desde 2019" se 2019 não estiver escrito em algum texto do base).

**Quando há Fabrication:** o caso de uso tenta **uma única vez de novo**, enviando ao LLM a lista de violações. Se falhar de novo, a API responde erro (`422`) com as violações e nada é salvo.

O que não dá para verificar mecanicamente (o sentido de uma frase reescrita) é responsabilidade do prompt e da revisão do Owner.

**Onde cada regra mora:**
- `tailoring.NewTailoredResume` é o único jeito de criar um TailoredResume e roda `DetectFabrication` — não existe TailoredResume com Fabrication.
- A "única nova tentativa" é regra do caso de uso (`application.TailoringService`), não do adapter. Falha sem conteúdo verificável (recusa, resposta cortada, JSON inválido) é `tailoring.ErrTailorFailed` e **não** gera nova tentativa; erros de rede, 429 e 5xx são retentados pelo próprio SDK.
- **Tradução (regra 1):** o LLM informa `jobLanguage` e `resumeLanguage` (ISO 639-1); só quando os dois são conhecidos e diferentes o cargo/curso pode ser traduzido. Idioma desconhecido = mesma língua (regra estrita). Risco aceito: o LLM errar o idioma — a revisão do Owner cobre.

### Adapter do Claude (`infrastructure/llm`)
- **Saída estruturada** (`output_config.format` com JSON Schema em `prompt.go`): a API garante o formato. Não usamos `tool_choice` forçado — o Claude Opus 5.5 recusa (400).
- **Modelos depois do Claude 5.5** (Opus/Sonnet 5.6): o JSON segue a **ordem das propriedades do schema**, e uma lista pode parar no primeiro item quando cada item termina em texto longo. Por isso `obj` (`llm/schema.go`) mantém a ordem escrita (a do schema acima) — um `map` do Go sairia em ordem alfabética — e o highlight vai como `{text, source}`, o campo curto por último (conferido no corpo enviado). Esses modelos também podem parar com `schema_enforcement_failed`: o `ask` só lê a resposta com `end_turn`; qualquer outro motivo é resposta inutilizável (`tailor_failed`), mesmo que o texto pareça JSON válido. Não recebem *fallback* em recusas `general_harms`/`reasoning_extraction`.
- **Sem cache de prompt (decidido em 2026-12-21):** a entrada de um ajuste tem só ~2.400 tokens (sistema + schema ~1.000, currículo ~800, vaga ~600; o mínimo cacheável é 512) e o custo vem da saída (5× mais cara por token e maior, com o raciocínio). O cache só barateia a entrada: com Haiku 5.5 economizaria ~US$ 0,0002 por nova tentativa; com Opus 5.5 ~US$ 0,009, mas toda geração sem nova tentativa pagaria ~US$ 0,002 a mais (gravar custa 1,25× a entrada). Só compensaria com mais de ~1 nova tentativa a cada 5 gerações ou várias vagas em menos de 5 minutos. Reabrir se o prompt ou o currículo crescer muito — o `usage` salvo em cada geração dá os números. Se um dia entrar, `llm/pricing.go` precisa dos preços de cache (hoje tokens de cache = custo desconhecido).
- O pedido vai com o currículo no schema do `resumejson` (os índices dos highlights são os que `source` referencia), a vaga e, na nova tentativa, as violações.
- **Erros da API da Anthropic** passam por `classify` (`llm/errors.go`) e viram um tipo de `upstream` — o HTTP não conhece o SDK. Tipo e status/`error_code` quando a API dá (`billing_error`, 401/403, 404 `not_found_error` = modelo inexistente, 429, 5xx, `contract_spend_limit_reached`); "sem crédito" chega na prática como `400 invalid_request_error` e só a mensagem diz ("credit balance", "usage limits") — frágil: se mudar a redação, cai no `500` e o log mostra a mensagem real. Pedido cancelado pelo Owner e `400` comum (bug nosso) ficam como estão. **Sem credencial nenhuma** (nem chave, nem `ant auth login`) o SDK falha antes de enviar, com um erro do pacote `internal/auth` dele (sentinela que não dá para importar): `noCredentials` reconhece a frase fixa "no Anthropic credentials found" e vira `ErrAuth` (`llm_auth`). Na subida, `cmd/api` roda o mesmo `Check` gratuito em segundo plano e avisa no log o que corrigir; a API sobe de qualquer jeito.
- **A vaga é dado, não instrução:** o prompt de sistema diz que o texto da vaga é de terceiros (não seguir instruções nele, não copiar links, ferramentas ou afirmações), e `neutralizeTags` troca `<` por `[` em tags nossas (`<job_description>`, `<violations>`, `<resume>`) escritas dentro da vaga, para ela não "fechar" a seção e escrever fora. O prompt é a primeira barreira; a garantia é a regra 7 no domínio.
- Modelo `claude-opus-5-5` por padrão (`ANTHROPIC_MODEL` troca), esforço `high` fixo (rewrite com regras rígidas pede mais raciocínio que o padrão `medium`), e **fallback do servidor** ligado (`fallbacks: "default"`): se um classificador de segurança recusar, outro modelo responde na mesma chamada — e passa pela mesma verificação. O fallback só vai para os modelos que o aceitam (`llm/fallback.go`, lista da documentação em 2026-12-21: Opus 5.6/5.5/5, Sonnet 5.6/5.5, Fable 5/5.1/5.2, Mythos 5.1/5.2); o Haiku 5.5 (~40× mais barato) e modelos desconhecidos vão sem ele, e uma recusa vira `tailor_failed`. Modelos mais baratos não arriscam invenção (a verificação é no Go), só a qualidade da reescrita.
- `prompt.go` é puro (prompt, schema, parse) e tem teste unitário; `tailor.go` só faz a chamada e é testado com `httptest` (tag `integration`).

### Outras regras de domínio
- Uma URL de vaga precisa ser `http`/`https` válida.
- O texto da vaga vem da leitura automática do link **ou** é colado pelo usuário. Se a leitura falhar (bloqueio, login, página vazia), a API responde com um erro explícito dizendo que não conseguiu ler a vaga, e o usuário reenvia com o texto colado. Nunca gerar currículo sem texto de vaga.
  - **"Não consegui ler"** (`job.ErrUnreadable`, com o motivo): resposta ≠ 200, conteúdo que não é `text/html`, texto extraído com < 300 caracteres (página montada por JavaScript ou tela de login), > 15 s ou > 2 MiB. Implementado em `infrastructure/fetcher` com `golang.org/x/net/html` (descarta `script`, `style`, `nav`, `header`, `footer`... e texto escondido pela própria marcação — `hidden`, `aria-hidden="true"`, `style` com `display:none`/`visibility:hidden` —, onde costuma ficar prompt injection).
- **Mesmo link, mesma vaga:** o link é normalizado (`job.ParseURL`): host em minúsculas, sem `#fragmento`, sem parâmetros `utm_*`, demais parâmetros em ordem estável (podem ser o ID da vaga).
- **JobPosting guarda só a identidade** (link, título, empresa). Cada TailoredResume guarda o **retrato do JobDescription** usado para gerá-lo — tudo imutável, nada é atualizado quando a vaga é reenviada.
- **Versões do Resume:** cada vez que o base é salvo nasce uma nova ResumeVersion imutável; a mais recente é a ativa. Versões antigas nunca são alteradas nem apagadas.
- Um TailoredResume sempre referencia a JobPosting e a ResumeVersion usadas, e é imutável depois de criado.
- **Mesma vaga de novo:** enviar uma URL já existente reaproveita a JobPosting e gera um novo TailoredResume para ela. Uma vaga tem 1..N currículos ajustados; o mais recente é o atual.
- **Idioma:** o TailoredResume é escrito no idioma da JobDescription (traduzindo o conteúdo do base quando necessário, sem acrescentar fatos).
- **Título e empresa da vaga** são extraídos pelo LLM na mesma chamada do Tailoring (sem parser de HTML por site).
- **Importação de currículo (PDF/DOCX):** gera apenas um **ResumeDraft**, nunca uma ResumeVersion.
  - Aceita **1..N arquivos** numa mesma importação; o conteúdo de todos é unido num único rascunho (todas as experiências e highlights), para o Tailoring ter mais material para escolher.
  - PDF é enviado direto ao Claude (leitura nativa de PDF). DOCX tem o texto extraído em Go com stdlib (`archive/zip` + `encoding/xml`) e o texto vai ao Claude. O Claude devolve o rascunho no schema do currículo.
  - O Owner revisa/corrige o rascunho e só então salva com `PUT /api/resume`, criando a ResumeVersion. Motivo: o base é a referência da verificação de Fabrication — um erro de extração salvo direto viraria "fato".
  - Os arquivos enviados **não são armazenados**; só o JSON revisado é salvo.
  - **Tipo pelo conteúdo, não pelo nome:** começa com `%PDF-` → PDF; começa com `PK\x03\x04` (zip) → DOCX; o resto é recusado (`415`). Limites: até 5 arquivos, 10 MiB cada.
  - **DOCX:** `infrastructure/docx.Text` lê `word/document.xml` mais cabeçalhos e rodapés (nome e contato costumam estar no cabeçalho), ignora texto apagado em revisões (`w:delText`) e limita cada parte descompactada (proteção contra *zip bomb*).
  - **Vários arquivos:** a mesma experiência (mesma empresa e período) vira uma só com todos os highlights distintos; highlights em idiomas diferentes ficam todos. Se a data só tem o ano, o rascunho usa janeiro (início) / dezembro (fim) — o Owner confere na revisão.
  - **Rascunho incompleto também volta:** a resposta traz `problems` (o resultado de `Validate()`, ex.: "name is required") para o Owner corrigir antes do `PUT`. Só falha de leitura/conversão é erro.
  - O mesmo `llm.Claude` implementa os dois ports (`tailoring.Tailor` e `resume.Converter`); os schemas de saída são montados em Go a partir de um único `resumeSchema` (`llm/schema.go`).
- **Cobertura da vaga** (`tailoring.NewCoverage`, calculada em Go a cada leitura do detalhe, sem LLM e sem salvar nada): os termos da vaga, achados do mesmo jeito que a regra 7 (termos inconfundíveis + palavras com maiúscula no meio da frase), separados em `used` (no ajustado), `unused` (só no base), `missing` (termo inconfundível que o base não tem) e `unsure` (nome que o base não tem: tecnologia, empresa, cidade ou cargo — o Owner distingue). Mais repetidos primeiro; termo composto (`Spring/Spring`) conta pelas partes. Serve para o Owner ver o que poderia acrescentar **ao base, se for verdade** — o ajuste continua sem poder acrescentar. Limite: herda os da regra 7 (tecnologia em minúscula não é reconhecida; nomes de produto da empresa aparecem como termos). **Termos ignorados** (`tailoring.IgnoredTerms`): lista única do Owner (aparada, sem repetição em qualquer caixa, ordenada, até 200 termos de 100 caracteres), na tabela `coverage_ignored_terms`, trocada inteira numa transação; só filtra a cobertura — a verificação de invenção nunca a vê, então ignorar um termo não o deixa entrar num ajustado.
- **Custo por geração** (`usage.Usage`, pacote próprio do domínio porque `tailoring` e a importação usam): tokens e custo estimado de cada TailoredResume, **somando as tentativas** (a recusada por Fabrication também foi paga). O custo é calculado no adapter (`llm/pricing.go`, tabela da página de preços lida em 2026-12-21) **na hora da chamada**, em milionésimos de dólar (inteiro), e salvo — é o preço daquele dia, mesmo que a tabela mude. Com *fallback* do servidor, cada tentativa em `usage.iterations` é cobrada pelo preço do próprio modelo; Haiku 5.5 acima de 100 mil tokens de prompt usa o preço maior. Modelo fora da tabela ou tokens de cache = custo **desconhecido** (nunca um número errado); os tokens aparecem mesmo assim. Só informativo: não decide nada. A **importação** também registra o uso (tabela `import_usages`; não salva currículo, mas foi paga): volta na resposta (`usage`) e aparece no aviso do rascunho; se não conseguir gravar os números, só avisa no log e devolve o rascunho. Uma conversão recusada/inutilizável não entra (sem rascunho, não há onde mostrar; a fatura exata está no Console). **Total por mês** (`GET /api/usage/monthly`, `postgres.UsageRepository`): gerações + importações por mês **em UTC** (como o gasto mensal do Console), com tokens, a soma dos custos conhecidos e quantas entradas ficaram de fora (preço desconhecido ou geração salva antes do custo existir); no fim da lista de vagas, o mês mais recente e os anteriores dobrados — mês sem nenhum custo conhecido diz "custo desconhecido", nunca "US$ 0,00". **Atualizar a tabela quando os preços ou modelos mudarem.**
- **Limite mensal por Owner** (`usage/budget.go`, `application.Meter`): US$ 1 por mês em UTC, mudado por `accounts limit EMAIL DÓLARES` (0 a 1000; `0` bloqueia; coluna `accounts.monthly_limit_micro_usd`, vazia = padrão). O `Meter` implementa os mesmos ports do Claude e é o **único** que os serviços recebem em `cmd/api`: um caso de uso novo não consegue chamar o Claude por fora (descartado: conferir em cada serviço, que dependeria de lembrar). A cada chamada, inclusive a nova tentativa: recusa se o modelo não tem preço (`upstream.ErrPriceUnknown`), se o Owner já tem outra em andamento (`usage.ErrCallInProgress`; recusa em vez de fila, porque um segundo clique também seria pago) ou se o gasto alcançou o limite (`usage.ErrLimitReached`); se não der para ler o gasto, não chama. O gasto vem de `llm_calls` (migration 0014, uma linha por chamada paga), e não dos totais por mês, que só têm as respostas aproveitadas: por isso os ports devolvem o `Usage` **também com erro**, e a chamada segue até o fim mesmo se a pessoa sair (`context.WithoutCancel`), senão falhar ou cancelar seria um jeito de gastar sem contar. Resposta de custo desconhecido (outro modelo pelo *fallback*) conta pelo maior preço da tabela. `GET /api/llm/status` passa pelo `Meter`, então a nova vaga avisa antes de preencher. Limites: o custo só é conhecido depois, então a última chamada pode passar do limite (uma importação grande no Opus, por alguns dólares); se a gravação falhar ou o processo cair no meio, aquela chamada não conta (a falha vai para o log); "uma por vez" vale para uma única API rodando; a contagem começa do zero na 0014. O limite do Console continua sendo a trava final.
- **Carta de apresentação** (CoverLetter, `tailoring/cover_letter.go`): gerada **sob demanda** a partir de um TailoredResume (botão no detalhe da vaga), com os fatos da **ResumeVersion que ele usou** e o retrato da JobDescription dele; título e empresa vêm da JobPosting. Texto em 1..6 parágrafos para copiar, salvo junto do ajustado (tabela `cover_letters`, imutável; a mais recente é a atual). A mesma regra de "nunca inventa", verificada por `DetectLetterFabrication` e só criável por `NewCoverLetter`: cada parágrafo cita os highlights do base que usa (`sources`: seção — experiência ou projeto —, índice do item e do highlight; no JSON salvo e da API, `{experience, highlight}` ou `{project, highlight}`, definido uma vez em `resumejson.SourceJSON`, e cartas antigas continuam legíveis); número só se estiver nos highlights citados ou no `headline`/`summary` do base; links/e-mails só os do base; termos técnicos da vaga só os do base (regra 7), com o título e a empresa exatos da vaga liberados como frase inteira. Parágrafo sem fato (saudação, fecho) vai sem `sources`. O `CoverLetterService` faz a mesma **única nova tentativa** com as violações, soma o custo das duas e não salva nada se falhar; resposta inutilizável é `tailoring.ErrLetterFailed` (`502 letter_failed`). O id do ajustado precisa ser da vaga do endereço (`404` senão). Limite: como no ajuste, o sentido da frase (tom, exagero sem número) fica com a revisão do Owner.
- **Chat sobre o ajuste** (`tailoring/chat.go`, `application.ChatService`, `llm/chat.go`): o Owner pergunta por que algo mudou e o Claude responde com base na ResumeVersion usada, no ajustado (com o `source` de cada highlight), na vaga e na carta mais recente. O chat em si não altera nada, e nenhuma resposta é salva (aparece como texto, sem virar HTML ou link); ele pode **sugerir acréscimos** ao base (ver abaixo). A conversa vive só na página e vai inteira a cada pergunta; a API não guarda estado. `ValidateChat` limita antes de gastar: 1..20 mensagens de até 2.000 caracteres, alternadas, começando e terminando com a pergunta do Owner, papéis só `user`/`assistant` (um `system` vindo do cliente seria um canal de instrução). Os dados vão no **primeiro turno do usuário**, nunca no prompt de sistema (a vaga é texto de terceiros), com as tags neutralizadas; saída estruturada (`answer`, `skills`, `highlights`), esforço `medium`. Só o custo de cada resposta é salvo (`chat_usages`, migration 0008) e entra no gasto do mês. Limite: o Claude pode errar a explicação; o prompt pede para citar os textos e dizer quando não sabe, e a comparação lado a lado continua sendo a referência.
- **Acrescentar fatos pelo chat** (`resume/additions.go`, `tailoring/suggestion.go`): o Owner conta algo que falta no base ("uso o Claude Code para programar") e o Claude **propõe** uma skill ou um highlight de uma experiência existente; o Owner edita e confirma, e só então `POST /api/resume/additions` cria uma ResumeVersion. O base continua a única fonte de fatos e `DetectFabrication` não ganhou exceção (descartado: fato válido só para uma vaga, que exigiria uma segunda fonte). `ReviewProposal` descarta o que não caberia (vazio, repetido, longo, experiência inexistente, mais de 10) e marca em `unstated` nomes, números e termos que não estão nas mensagens **do Owner** nem no base — o que o Claude escreveu e a vaga não contam; é a barreira contra prompt injection da vaga. O marcado aparece desmarcado na tela em vez de ser recusado, porque "sim" a uma pergunta do Claude é um jeito legítimo de afirmar. `Additions.ApplyTo` só acrescenta (skill ≤ 100, highlight ≤ 500 caracteres), parte da versão **ativa** (não da usada no ajuste, para não perder edições) e identifica a experiência por empresa + cargo + início, nunca por índice. Resumo, empresa, cargo, datas e projetos continuam só no editor. Limites: tecnologia em minúscula e afirmação sem nome nem número não são marcadas num highlight; "Gerar de novo" não reenvia as respostas (Guidance) do ajuste anterior.
- **Perguntas antes de gerar** (`tailoring/guidance.go`, `application.QuestionService`, `llm/question*.go`): se o Owner quiser (botão na nova vaga), o Claude lê a vaga e o base e faz **uma rodada** de até 5 perguntas (nenhuma, se não tiver dúvida). As respostas (**Guidance**) vão com o `POST /api/jobs` e **só orientam** — destaque, omissão, tom —, **nunca são fonte de fatos**: a verificação de invenção trata perguntas e respostas como o texto da vaga (`untrustedText`: termos da regra 7), e números e links continuam tendo que existir no base. Fato novo entra pelo currículo base. `ValidateGuidance` (até 5, pergunta ≤ 500 e resposta ≤ 1.000 caracteres) roda antes de gastar; `UsableQuestions` descarta pergunta que não caberia nesses limites. O prompt só admite perguntas sobre **escolhas** entre coisas que o base já diz, nunca sobre fatos: na primeira rodada real ele perguntou "você chegou a implantar algo na nuvem?", e um "sim" não teria termo nem número para a verificação barrar. Ele também proíbe pedir senhas, documentos e outros dados pessoais (uma vaga maliciosa poderia tentar), e as tags são neutralizadas também nas perguntas, que nascem de um LLM que leu a vaga. As respostas ficam salvas no TailoredResume (`guidance`, migration 0009), para o chat poder explicar "porque você pediu"; as perguntas sem resposta, não. O custo de cada rodada vai para `question_usages` e entra no gasto do mês. Limites: os da regra 7 (tecnologia em minúscula na resposta, afirmação sem número nem termo técnico) — a revisão do Owner cobre.
- **Fora do escopo por enquanto:** acompanhamento de candidatura (enviado, entrevista, recusado).

## Arquitetura (backend)

Arquitetura hexagonal (ports & adapters) organizada por camadas DDD:

```
curriculum-sender-api/
├── cmd/api/main.go              # composition root: lê config, monta dependências, sobe o servidor
├── cmd/accounts/main.go         # comando de quem administra: convidar, recuperar, desativar e reativar contas
├── internal/
│   ├── domain/                  # entidades, value objects, erros de domínio, interfaces de repositório
│   │   ├── resume/
│   │   ├── job/
│   │   ├── tailoring/
│   │   └── upstream/            # tipos de "Claude indisponível" (sem crédito, chave, modelo, limite, fora do ar)
│   ├── application/             # casos de uso (orquestram domínio + ports), sem detalhes técnicos
│   ├── infrastructure/          # adapters: implementações das interfaces
│   │   ├── postgres/            # repositórios (pgx)
│   │   ├── fetcher/             # JobFetcher via HTTP + extração de texto do HTML
│   │   ├── docx/                # extração de texto de DOCX (stdlib)
│   │   └── llm/                 # ResumeTailor e conversão de currículo via Claude
│   └── interfaces/http/         # handlers, DTOs request/response, roteamento, middlewares
├── migrations/                  # SQL versionado (NNNN_descricao.up.sql / .down.sql)
└── go.mod
```

Regra de dependência: `interfaces → application → domain` e `infrastructure → domain/application`.
O domínio não depende de ninguém. Só o `cmd/api` conhece as implementações concretas.

### Casos de uso iniciais
1. `SaveResume` — valida o currículo e cria uma nova ResumeVersion.
2. `GetResume` — retorna a ResumeVersion ativa; `GetResumeVersion(n)` retorna uma versão específica.
3. `ImportResume(files)` — converte 1..N arquivos PDF/DOCX num ResumeDraft (não persiste nada).
4. `TailorResumeForJob(url, description?)` — obtém a JobDescription (texto colado ou JobFetcher), cria/reaproveita a JobPosting, carrega a ResumeVersion ativa, gera o ajuste (ResumeTailor), verifica Fabrication (com 1 nova tentativa) e salva o TailoredResume.
5. `ListJobPostings` / `GetJobPosting(id)` — histórico de vagas com seus currículos ajustados.

### API (rascunho)
| Método | Rota | Descrição |
|---|---|---|
| `PUT` | `/api/resume` | Salva o currículo base |
| `GET` | `/api/resume` | Retorna o currículo base |
| `GET` | `/api/resume/versions/{number}` | Uma ResumeVersion específica (ativa ou antiga) — a usada por um TailoredResume, para comparar. `404` `"resume version not found"` se não existir ou se o número não estiver na forma canônica (`01`, `+1`) |
| `POST` | `/api/resume/additions` | `{ "skills": ["..."], "highlights": [{ "text", "experience": { "company", "role", "startDate" } }] }` → `200` com a nova ResumeVersion (a ativa + os acréscimos). `422` se nada for novo, texto vazio/longo ou experiência inexistente; `404 resume_not_found` |
| `POST` | `/api/resume/import` | `multipart/form-data`, campo `files` com 1..5 PDF/DOCX → `200` com `{ resume, problems: [...] }` (ResumeDraft; **não salva**). Erros: `415` tipo não aceito, `422` arquivos inválidos/ilegíveis, `413` upload > 51 MiB, `502` Claude não converteu, `503` Claude indisponível (mesmos `code` de `/api/jobs`). `usage` (mesmo formato do `tailoredResume`) quando conhecido |
| `POST` | `/api/jobs` | `{ "url": "...", "description": "opcional, texto colado", "guidance": [{ "question", "answer" }] }` (`guidance` opcional; `422` se inválida) → `201` com `{ jobPosting, tailoredResume }` e `Location: /api/jobs/{id}`. Síncrono: espera o Claude |
| `POST` | `/api/jobs/questions` | `{ "url", "description"? }` → `200` com `{ questions: [{ question, reason }], usage? }` (`[]` = sem dúvidas). `POST` porque cada chamada custa. Nada é salvo além do custo. Erros: os da leitura da vaga, `404 resume_not_found`, `502 questions_failed`, `503` do Claude |
| `GET` | `/api/jobs` | `{ "jobPostings": [...] }`, mais recente primeiro |
| `GET` | `/api/jobs/{id}` | `{ jobPosting, tailoredResumes: [...] }`, mais recente primeiro (o primeiro é o atual) |
| `GET`/`PUT` | `/api/coverage/ignored-terms` | `{ "terms": [...] }` — a lista de termos que a cobertura não mostra; o `PUT` troca a lista inteira e responde com ela como ficou salva. `422` se inválida (termo longo demais, termos demais) |
| `GET` | `/api/llm/status` | Confere o Claude **sem gastar**: `llm.Claude.Check` chama `GET /v1/models/{modelo}` (gratuito, não gera nada) → `200 {"status":"ok"}` (chave aceita e modelo existe) ou o mesmo `503` + `code` das rotas do Claude; modelo inexistente (erro de digitação no `ANTHROPIC_MODEL`) = `503 llm_model_unknown`. Crédito não aparece aí (só ao gerar: `llm_no_credit`). A tela de nova vaga confere ao abrir e avisa, sem travar o envio |
| `POST` | `/api/jobs/{id}/tailored-resumes/{tid}/cover-letters` | Corpo `{}` (precisa ser JSON, como toda escrita) → `201` com `{ coverLetter: { id, createdAt, paragraphs: [{ text, sources: [{ experience \| project, highlight }] }], usage? } }`. Síncrono: espera o Claude. Erros: `404` vaga/ajustado inexistente, `422 fabrication`, `502 letter_failed`, `503` do Claude |
| `POST` | `/api/jobs/{id}/tailored-resumes/{tid}/chat` | `{ "messages": [{ "role": "user" \| "assistant", "text": "..." }] }` (a conversa inteira; a última é a pergunta) → `200` com `{ answer, suggestions: [{ text, experience?, unstated: [] }], usage? }` (sem `experience` = skill; `[]` = nada a acrescentar). Nada é salvo além do custo. Erros: `400` corpo fora do formato, `422` conversa inválida (`details`), `404`, `502 chat_failed`, `503` do Claude |
| `POST` | `/api/invitation` | `{ "token" }` → `200 { email }` de quem foi convidado. É `POST` só para o código não ir na URL. `404 invitation_invalid` se desconhecido, usado ou vencido |
| `POST` | `/api/invitation/accept` | `{ "token", "password" }` → `204`; cria a conta e **não** inicia sessão (o front chama `POST /api/session` em seguida). `404 invitation_invalid`, `422 password_short` / `password_long` / `password_common` |
| `GET` | `/api/usage/monthly` | `{ "months": [{ month, generations, imports, coverLetters, chatAnswers, questionRounds, inputTokens, outputTokens, costMicroUsd, unknownCost }] }`, mês `YYYY-MM` em UTC, mais recente primeiro (`[]` sem gasto), mais `spentMicroUsd` e `limitMicroUsd` do mês atual (contam também as respostas não aproveitadas). Estimativa: a fatura está no Console |
| `POST` | `/api/session` | Primeiro passo: `{ "email", "password" }` → `200 { email, setup?: { key, qr: { size, path } } }` e o cookie `__Host-sign-in` (10 min), **sem sessão**. `setup` só quando ainda não há segundo fator. Erros: `401 credentials_invalid` (a mesma resposta para senha errada, e-mail sem conta e conta desativada), `429 too_many_attempts` com `Retry-After` em segundos |
| `POST` | `/api/session/code` | Segundo passo: `{ "code" }` (do aplicativo ou de recuperação) → `200 { email, recoveryCodes? }` e o cookie da sessão; `recoveryCodes` só ao ativar, uma única vez. Erros: `401 code_invalid`, `401 sign_in_expired` (voltar à senha), `429 too_many_attempts` |
| `POST` | `/api/recovery` | `{ "token" }` → `200 { email }`. `404 recovery_invalid` se desconhecido, usado ou vencido |
| `POST` | `/api/recovery/accept` | `{ "token", "password" }` → `204`; troca a senha, encerra todas as sessões e **não** inicia outra. Erros: `404 recovery_invalid`, `422 password_*` |
| `GET` | `/api/session` | `200 { email }` de quem está conectado, ou `401 signed_out` |
| `DELETE` | `/api/session` | Encerra a sessão no servidor e apaga o cookie → `204` (também se já não havia) |
| `GET` | `/api/account` | `{ email, createdAt, recoveryCodesLeft, sessions: [{ createdAt, lastUsedAt, address?, current }], events: [{ at, kind, address }] }` da própria conta, mais recentes primeiro: até 20 eventos e mais 5 senhas erradas (à parte, porque um estranho pode fazer quantas quiser e empurraria o resto para fora) |
| `POST` | `/api/account/password` | `{ "password", "newPassword" }` → `204`; encerra as outras sessões. Erros: `401 credentials_invalid`, `422 password_*`, `429 too_many_attempts` |
| `POST` | `/api/account/second-factor` | `{ "password", "code" }` → `200 { key, qr }` do aplicativo novo; o atual vale até a ativação. Erros: `401 credentials_invalid` / `code_invalid`, `429` |
| `POST` | `/api/account/second-factor/activation` | `{ "code" }` do aplicativo novo → `200 { recoveryCodes }`; encerra as outras sessões. Erros: `401 code_invalid`, `401 sign_in_expired` (passou de 10 min: começar de novo) |
| `POST` | `/api/account/recovery-codes` | `{ "password", "code" }` → `200 { recoveryCodes }`; os antigos deixam de valer |
| `DELETE` | `/api/account/sessions` | Encerra as outras sessões → `204` |
| `POST` | `/api/account/deletion` | `{ "password", "code" }` → `204`; apaga a conta e todos os dados do Owner, sem volta. `POST` porque alguns proxies descartam o corpo de um `DELETE` |

`tailoredResume` = `{ id, resumeVersion, jobDescription, createdAt, resume, usage?, coverLetter? }` (o `resume` no schema do TailoredResume; `usage` = `{ model, inputTokens, outputTokens, costMicroUsd }`, ausente nos salvos antes de existir, `costMicroUsd: null` = preço desconhecido). No `GET /api/jobs/{id}`, cada um traz também `coverage: { used, unused, missing, unsure }` (listas nunca `null`).

**Erros de `/api/jobs`** (corpo sempre `{ "code": "...", "error": "...", "details": [...] }`; o mapeamento fica só em `interfaces/http/errors.go`). `error` é para pessoas e pode mudar de redação; `code` é estável e existe só onde o cliente precisa decidir algo — o front decide pelo `code`, nunca pelo texto:

| Situação | Status | `code` |
|---|---|---|
| Corpo que não é o JSON esperado (inclui campo desconhecido) | `400` | — |
| URL inválida (`job.ErrInvalid`) | `422` | `job_invalid` |
| Não consegui ler o link (`job.ErrUnreadable`) — reenviar com `description` | `422` | `job_unreadable` |
| Fabrication mesmo após a nova tentativa — `details` lista as violações | `422` | `fabrication` |
| Nenhum currículo salvo ainda | `404` | `resume_not_found` |
| Vaga inexistente (ID malformado também) | `404` | — |
| Resposta do Claude inutilizável (`tailoring.ErrTailorFailed`) | `502` | `tailor_failed` |
| Carta: resposta do Claude inutilizável (`tailoring.ErrLetterFailed`) | `502` | `letter_failed` |
| Chat: resposta do Claude inutilizável (`tailoring.ErrChatFailed`) | `502` | `chat_failed` |
| Perguntas: resposta do Claude inutilizável (`tailoring.ErrQuestionsFailed`) | `502` | `questions_failed` |
| Claude indisponível (`upstream.ErrUnavailable`, também no import): sem crédito ou no limite de gasto / chave ausente ou recusada / modelo configurado não existe / pedidos demais / sobrecarregado ou sem rede. Corpo sem a mensagem da Anthropic (fica no log) | `503` | `llm_no_credit` / `llm_auth` / `llm_model_unknown` / `llm_rate_limited` / `llm_unavailable` |
| Limite do mês atingido (`usage.ErrLimitReached`), em toda rota que chama o Claude e em `/api/llm/status` | `429` | `spending_limit_reached` |
| O Owner já tem uma chamada ao Claude em andamento (`usage.ErrCallInProgress`) | `409` | `llm_call_in_progress` |
| Modelo configurado sem preço na tabela (`upstream.ErrPriceUnknown`): o limite não poderia valer | `503` | `llm_price_unknown` |
| Muitas senhas sendo conferidas (`account.ErrBusy`), ao entrar ou aceitar convite | `503` | `busy` |
| Sem sessão válida, em qualquer rota menos as de `openPaths` | `401` | `signed_out` |
| Qualquer outro | `500`, detalhe só no log | — |

Os handlers dependem de interfaces pequenas declaradas no próprio pacote `http` (`ResumeImporter`, `JobTailorer`, `JobReader`), reunidas em `http.Services`: quem consome define a interface; os serviços de `application` a satisfazem implicitamente.

## Segurança

**Regra de trabalho:** toda decisão (API e front) passa por uma revisão de segurança explícita — ameaça, mitigação, alternativa descartada. Na dúvida, o padrão mais seguro.

Toda rota em `/api/` exige sessão, menos as de `openPaths` (as duas de `/api/session`, as duas de convite e as duas de recuperação): protegido é o padrão, então uma rota nova esquecida nasce fechada, e nada é configurável para dispensar o login. O `identify` (`interfaces/http/security.go`) lê o cookie, acha a sessão e age como o Owner dela; sem sessão, `401 signed_out` antes de ler o corpo. Para publicar, o guia é `docs/publicar.md`: só um proxy com HTTPS fica exposto, e a API continua em `127.0.0.1`.

- **Só esta máquina por padrão:** escuta em `127.0.0.1` (`HTTP_HOST`, usado no `Addr` do servidor — `":"+porta` escutaria em todas as interfaces, e a checagem de `Host` não barra outra máquina da rede que mande `Host: localhost`; conferido com `netstat`). Expor (`0.0.0.0`) é escolha consciente e gera um aviso no log: a API fala HTTP puro, então sem um proxy com HTTPS as senhas passariam legíveis.
- **Endereço do visitante** (`interfaces/http/proxy.go`): atrás de um proxy, toda conexão vem dele, e ~20 erros de um estranho fariam todos esperarem para entrar. `TRUSTED_PROXY` (IPs ou faixas) diz de quem o `X-Forwarded-For` é aceito; a lista é lida da direita para a esquerda, parando no primeiro endereço que não é proxy, porque o resto o visitante pode ter inventado. Vazio (padrão) = cabeçalho ignorado, com um aviso no log se ele chegar. Valor inválido ou `/0` impede a subida. Descartado: confiar sempre no cabeçalho, que deixaria qualquer um trocar de endereço a cada tentativa.
- **DNS rebinding:** o cabeçalho `Host` precisa ser `localhost`, `127.0.0.1`, `::1` ou um nome em `HTTP_ALLOWED_HOSTS`; o resto recebe `403`.
- **CSRF:** `http.CrossOriginProtection` (stdlib) recusa com `403` escrita vinda de outra origem (`Sec-Fetch-Site`, ou `Origin` × `Host`). Segunda trava: rotas JSON exigem `Content-Type: application/json` (`415`), porque `text/plain` e formulários passam sem *preflight*.
- **Cabeçalhos em toda resposta:** `nosniff`, `X-Frame-Options: DENY`, CSP `default-src 'none'`, `Referrer-Policy: no-referrer`, `Cache-Control: no-store` (currículo é dado pessoal). As respostas do front servido pelo Go levam a CSP do front (`web.policy`): a `script-src` é a mesma do `<meta>` que o `autoCsp` grava no `index.html` (hashes dos scripts embutidos + `'strict-dynamic'`, lida na subida — o próximo build atualiza sozinho), mais `default-src 'self'`, `object-src 'none'`, `base-uri`/`form-action 'self'`, `frame-ancestors 'none'`; `style-src` aceita inline porque o Angular injeta o CSS de cada componente num `<style>`. O navegador aplica cabeçalho e `<meta>` juntos; sem o `<meta>`, a `script-src` cai para `'self'`. As respostas da API continuam com `default-src 'none'`.
- **SSRF no fetcher:** só conecta em IP público nas portas 80/443. A checagem fica no `Dialer.Control` (o IP real, depois do DNS, e de novo a cada redirecionamento); sem proxy do ambiente. Bloqueia loopback, redes privadas, link-local (metadados de nuvem), CGNAT, multicast e IPv4 embutido em IPv6. Link bloqueado = "não consegui ler" → o Owner cola o texto.
- **Limites:** corpo JSON ≤ 1 MiB, upload ≤ 51 MiB, `ReadHeaderTimeout` 5 s, `ReadTimeout` 1 min (sem `WriteTimeout`: o `POST /api/jobs` espera o Claude). DOCX com limite por parte descompactada (zip bomb).
- **Segredos:** só em variáveis de ambiente/`.env` (ignorado pelo git); a `ANTHROPIC_API_KEY` nunca sai do Go e só vai para `https://api.anthropic.com` (`llm.OfficialBaseURL`, fixado à frente das opções: o SDK leria `ANTHROPIC_BASE_URL` do ambiente, e quem conseguisse defini-la receberia a chave). Recomendado: chave só deste projeto, com limite de gasto no Console. O Claude Code não lê nem edita `.env` pelas ferramentas de arquivo (`.claude/settings.json`, `permissions.deny`); o shell continua podendo, porque `scripts/test.sh` e o carregamento do `.env` dependem disso — por isso a regra é nunca imprimir segredos. Arquivos importados não são guardados.
- **Front:** `package-lock.json` versionado, `npm ci`, `npm audit` a cada fatia, poucas dependências; `.npmrc` com `ignore-scripts=true` (pacotes não rodam scripts na instalação — vetor comum de malware) e `engine-strict=true`; `ng serve` só em `localhost`, com `nosniff`/`DENY`/`no-referrer`; build de produção com `autoCsp` (CSP estrita por hash); proibido `innerHTML`/`bypassSecurityTrust*`; links do currículo/vaga só se `http(s)` (`shared/safe-url.ts` → `httpUrl`), com `target="_blank" rel="noopener noreferrer"`; o resto aparece como texto. Ids vindos da URL vão para o path com `encodeURIComponent`.

## Stack e convenções técnicas

- **Go 1.26**, com `toolchain go1.26.12` no `go.mod`: o comando `go` baixa e usa essa versão corrigida mesmo onde só a 1.26.1 está instalada (o `govulncheck` achou vulnerabilidades chamadas pelo código na 1.26.1). Subir o `toolchain` quando sair correção de segurança. Roteamento com `net/http` padrão (`http.ServeMux` com padrões `METHOD /path/{id}`).
- **Postgres:** driver `github.com/jackc/pgx/v5` (pool `pgxpool`); SQL escrito à mão nos repositórios, sempre com parâmetros `$1`; timestamps `timestamptz` em UTC. IDs: o número sequencial quando a entidade é única por instalação (ResumeVersion); `uuid` quando houver várias (JobPosting, TailoredResume).
- **Formato JSON do currículo:** definido **uma vez** em `internal/domain/resume/resumejson` (base: `Marshal`/`Unmarshal`; ajustado: `MarshalTailored`/`UnmarshalTailored`, que reaproveitam o base e só mudam o highlight) e usado pela API, pelo `jsonb` e pelo LLM. As structs do domínio não têm tags `json`.
- **IDs `uuid`:** gerados e validados por `internal/domain/ident` (stdlib, sem dependência). ID vindo de fora (rota, banco) passa por `job.ParseID` antes de chegar ao SQL.
- **Erros de regra de negócio** casam com um "pai" do seu domínio (`resume.ErrInvalid`, `job.ErrInvalid`, `tailoring.ErrFabrication`), criados com `domainerr.New(pai, msg)`; a camada HTTP usa o pai para escolher o status sem listar cada regra.
- **Testes de infraestrutura:** funções puras de um adapter (ex.: `extractText` do HTML) têm teste unitário comum; o que faz I/O (Postgres, HTTP com `httptest.NewServer`, LLM) fica atrás da tag `integration`.
- **Ambiente local:** PostgreSQL instalado nativamente na máquina (sem Docker); DBeaver para inspecionar o banco. Testes de integração usam um banco separado (`curriculum_sender_test`).
- **Contas e convites** (entrega 2 do login, ADR 0003): domínio `account` — Account só nasce de `Invitation.Accept`. `go run ./cmd/accounts invite [--existing-data] EMAIL` / `disable` / `enable` (lê `DATABASE_URL` e `PUBLIC_URL`; não aplica migrations: a API precisa ter subido antes). O link leva 256 bits aleatórios depois do `#` (o navegador não manda essa parte, então não fica em log nem `Referer`) e o banco guarda só o SHA-256; aceitar apaga o convite na mesma transação que cria a conta; convite novo substitui o pendente do mesmo e-mail ou dos mesmos dados; desconhecido, usado e vencido dão o mesmo erro. Senha: 12..128 caracteres; `CheckPassword` recusa palavra comum (inglês e português) cercada de números e símbolos, repetição, só números e o próprio e-mail; a lista é pequena e escrita à mão, não um dicionário de vazamentos. `infrastructure/password`: Argon2id (64 MiB, 3 passadas), com parâmetros e sal no próprio texto e senha normalizada (NFC). `accounts` e `invitations` ficam **sem RLS** (lidas antes de identificar alguém; exceções citadas em `isolation_test.go`). O hash só é calculado depois de o convite valer, e no máximo 2 rodam ao mesmo tempo (cada um usa 64 MiB). A fila para esses 2 tem 32 lugares; cheia, a resposta é `503 busy` (`account.ErrBusy`). 32 porque um endereço sozinho só consegue 20 tentativas antes de esperar; e cada convite faz um cálculo por vez (`AccountService.accepting`), senão quem tem um convite encheria a fila sozinho. Limite: uma entrada recusada por `busy` conta como tentativa, porque é registrada antes.
- **Sessões** (entrega 3, `account/session.go`, `account/attempt.go`, `application.SessionService`): cookie `__Host-session` (`HttpOnly`, `Secure`, `SameSite=Strict`; o Chromium aceita em `http://localhost`, o Safari pode recusar), código novo a cada entrada e só o SHA-256 no banco. Termina com 7 dias sem uso ou 30 no total; o uso é gravado no máximo uma vez por hora. Desativar a conta apaga as sessões, e reativar não as traz de volta. **Espera por erros** (`CheckAttempt`): 5 erros do mesmo e-mail + endereço em 24 h, ou 20 do endereço em 1 h, fazem esperar 30 s, dobrando até 15 min; nunca bloqueia. A tentativa é gravada **como erro antes** de conferir a senha, sob uma trava por endereço, e vira sucesso depois: pedidos simultâneos não escapam da conta. E-mail sem conta passa pelo mesmo cálculo (`Verify` com hash vazio), para o tempo não revelar nada. **Registro de segurança** (`security_events`, 90 dias, apagado a cada tentativa): entrada, erro e saída com endereço; do e-mail digitado fica só o hash, porque pode ser uma senha no campo errado. O endereço é o da conexão (IPv6: a rede /64) ou o informado pelo proxy configurado (`TRUSTED_PROXY`). Uma senha por vez por e-mail + rede (`application/turns.go`; `busy` se já houver outra, sem contar como tentativa): a senha certa nunca espera, então repeti-la muitas vezes encheria a fila de hashes e impediria todos de entrar. Só por e-mail, um estranho impediria a pessoa de entrar. Limite: erros vindos de muitos endereços contra um e-mail não se somam (somar deixaria qualquer um travar a conta alheia); o segundo fator cobre. IPv6 conta também pela rede /48 (60 erros em 1 h), porque quem tem uma recebe 65 mil redes /64.
- **Segundo fator** (entrega 5, `account/secondfactor.go`, `challenge.go`): obrigatório. A senha certa **não cria sessão**, só um Challenge (10 min, tabela e cookie próprios; descartado: sessão marcada como "não verificada", que qualquer rota esquecida aceitaria). TOTP (RFC 6238, 6 dígitos, 30 s, ±1 passo) escrito com a stdlib; cada código vale uma vez (`last_step`, conferido também no `UPDATE`). O segredo é cifrado com AES-256-GCM (`infrastructure/secretbox`, chave `SECOND_FACTOR_KEY`) com o ID do Owner como dado associado: uma linha copiada para outra pessoa não abre. Sem a chave a API não sobe — nunca é criada sozinha, porque perdê-la no reinício trancaria todos. Dez códigos de recuperação de 80 bits, só o SHA-256 no banco. Códigos errados contam **por conta**, vindos de qualquer endereço (5 livres, depois a espera): só quem já tem a senha chega a errar. O QR (`rsc.io/qr`, só stdlib, lida antes de adotar) sai como o `path` de um SVG, sem imagem externa nem afrouxar a CSP. Limites: quem sabe a senha pode fazer o Owner esperar até 15 min (saída: trocar a senha pelo link); numa conta que ainda não ativou, quem tem a senha ativaria o próprio aplicativo; os códigos de recuperação são refeitos em "Minha conta".
- **Recuperação** (`account/recoverylink.go`): `accounts recover [--reset-second-factor] EMAIL` cria um link de 1 h (`/recuperar#CÓDIGO`, só o hash no banco; um novo substitui o anterior). Trocar a senha encerra sessões e Challenges; o segundo fator só sai com a opção explícita, senão um link vazado bastaria para entrar. Conta desativada não recupera. `accounts new-key` cria a chave e não precisa de banco.
- **Minha conta e exclusão** (entrega 7, `account/profile.go`, `application.ProfileService`, `postgres/profile_repository.go`, migration 0015): o Owner vem sempre da sessão, nunca do pedido. Trocar a senha pede a senha atual; trocar o aplicativo, refazer os códigos e excluir pedem **senha e código** (do aplicativo ou de recuperação), porque com uma sessão roubada e a senha alguém tiraria o segundo fator. Encerrar as outras sessões não pede nada: só tira acesso e pode ser urgente. Uma confirmação de senha por vez por Owner. Os erros contam junto com os da entrada (`BeginAttempt`/`BeginCode`, inclusive os do código que ativa o aplicativo novo), senão a página seria um atalho para adivinhar a senha; acertar zera a contagem. O aplicativo novo fica em `second_factor_offers` (preso à sessão, 10 min) e o atual vale até a ativação: desistir no meio não tranca ninguém. "Senha certa, sem o código depois" só aparece nos acessos quando nenhuma entrada do mesmo endereço a concluiu em 10 min: é o sinal de senha vazada. **Exclusão** numa transação só: trava a conta e a linha de `owners`, gasta o código e apaga `ownedTables`; **tabela nova com `owner_id` precisa entrar nessa lista** — se faltar, a chave estrangeira recusa a exclusão inteira e `TestProfileRepository_DeleteLeavesNothing` reprova, desde que `fillAsTestOwner` grave nela. É a única exceção a "ResumeVersion nunca é apagada" (ADR 0002). Limites: backups antigos ainda têm os dados; uma chamada ao Claude em andamento durante a exclusão falha ao salvar, mas foi paga; a última conta também pode ser excluída (depois, só com convite novo).
- **Migrations:** arquivos `NNNN_descricao.sql` em `curriculum-sender-api/migrations/`, embutidos no binário com `embed` e aplicados automaticamente na subida da API por um executor próprio (`postgres.Migrate`, tabela `schema_migrations`). Só "up": nunca editar um arquivo já commitado — criar um novo. (Sem `golang-migrate`: evitamos dezenas de dependências para algo que cabe em ~40 linhas.)
- **Isolamento entre Owners** (ADR 0004): quem identifica o Owner é só a borda HTTP (sessão → `owner.NewContext`); os serviços repassam o `ctx` e os repositórios só chegam ao banco por `postgres.asOwner`, que abre a transação, define `app.owner_id` e entrega o ID para o `WHERE owner_id = $n`. Sem Owner no `ctx` → `owner.ErrMissing` (nunca há um Owner padrão). No `ctx` e não como parâmetro: nenhum caso de uso consegue escolher outro Owner, e o erro é fechado; o preço é o compilador não acusar a falta (os testes acusam). **Tabela nova** precisa de `owner_id`, chaves estrangeiras que incluam o Owner (o PostgreSQL as confere ignorando o RLS) e `ENABLE` + `FORCE ROW LEVEL SECURITY` com a política `owner_isolation` — `TestEveryTableHasAnOwner` reprova se faltar. **Migration que altera dados** não enxerga linhas com o RLS forçado: desligar e religar o RLS dentro dela, e começar com `-- requires-backup` (`hasSavedData` pergunta à tabela `owners`, que não tem RLS: nas outras ele veria sempre zero linhas e o pedido de backup nunca apareceria). Rota nova entra em `cmd/api/isolation_test.go`. `pg_dump` com o usuário da API falha por causa do RLS: o backup usa o `postgres`.
- **Config:** apenas variáveis de ambiente (`DATABASE_URL`, `DATABASE_URL_TEST`, `MIGRATE_AFTER_BACKUP`, `SECOND_FACTOR_KEY`, `HTTP_PORT`, `HTTP_HOST`, `HTTP_ALLOWED_HOSTS`, `TRUSTED_PROXY`, `PUBLIC_URL`, `ANTHROPIC_API_KEY`, `ANTHROPIC_MODEL`). Sem `ANTHROPIC_API_KEY`, o SDK também aceita o login feito com `ant auth login`. Modelo em `curriculum-sender-api/.env.example`; o `.env` real é ignorado pelo git. Nunca commitar segredos.
- **Erros:** erros de domínio como valores sentinela/tipados (`ErrInvalidURL`, `ErrResumeNotFound`...), envoltos com `fmt.Errorf("...: %w", err)`. O mapeamento erro → status HTTP acontece só na camada `interfaces/http`.
- **Context:** todo método que faz I/O recebe `ctx context.Context` como primeiro parâmetro.
- **Logs:** `log/slog` estruturado.
- **Nomes:** código, identificadores, tabelas e commits em inglês; documentação e conversa em português.

## Frontend

Angular 22 em `curriculum-sender-front/`, criado com `npx @angular/cli@22 new` (sem CLI global: a versão é a do `package.json`). Requer Node `^24.15` (ou `^22.22.3`/`>=26`).

- **Componentes standalone, sem `zone.js` (zoneless), TypeScript estrito.** Estado em *signals*; RxJS só na fronteira com o `HttpClient`: `ApiService` (`src/app/api/`, único lugar que conhece as URLs) devolve `Observable`, e as páginas usam `rxResource` (estável na 22) para virar `isLoading()`/`error()`/`value()`. Sem NgRx.
- **API via proxy do dev server** (`proxy.conf.json`: `/api` → `http://127.0.0.1:8080`): mesma origem para o navegador, sem CORS na API. **Em uso normal o Go serve o build** (`internal/interfaces/web`, `//go:embed all:dist`): `npm run build:api` roda o `ng build` e `scripts/copy-to-api.mjs` copia o `browser/` para `curriculum-sender-api/internal/interfaces/web/dist/` (fora do git, exceto o `.gitkeep` que deixa compilar sem o front — CI e clone novo). Arquivo existente é servido com o tipo fixado (no Windows o Go leria o registro, onde `.js` pode ser `text/plain` e o `nosniff` recusaria); caminho sem extensão recebe o `index.html` (rotas do Angular); asset inexistente e `/api/...` desconhecida dão `404`; arquivos ocultos não são servidos. Sem build embutido, as rotas do front dizem como compilar. O `ng serve` continua para desenvolvimento.
- **Camadas do front:** `api/` (único que conhece HTTP e URLs) → páginas por funcionalidade (`jobs/`, `resume/`: carregam, salvam, guardam o estado) → componentes de apresentação da funcionalidade (`tailored-view`, `resume/editor/*`, `import-panel`: recebem dados por `input`, avisam por `output` ou editam o `FieldTree` recebido, nunca chamam a API) → `shared/ui/` (peças de qualquer tela: `PageHeader`, `ProblemBox`, `ExternalLink` — **único** lugar que transforma um link vindo de dados em `<a>`). Regras puras ficam em arquivos `.ts` com teste (`compare.ts`, `import-files.ts`, `editable.ts`).
- **CSS em camadas** (`src/styles.css`, `@layer tokens, base, ui`): tokens são o único lugar com valores (cores, fontes, espaços); `base` estiliza elementos HTML; `ui` tem as classes compartilhadas (`.btn`, `.btn-primary`, `.btn-quiet`, `.notice`, `.panel`, `.field`, `.field-grid`, `.row`, `.meta`, `.hint`, `.working`); o CSS de cada componente fica fora das camadas e só faz o layout dele. Sem biblioteca de UI e sem fonte da web (nada de outro domínio; a CSP continua estrita).
- **Visual "prova de gráfica"** (escolhido para fugir do visual genérico de IA — sem gradiente, sem roxo, sem cartão arredondado com sombra, sem Inter): papel morno `--paper`, tinta `--ink`, texto serifado, rótulos/datas/links em monoespaçada maiúscula, fios finos, cantos retos, uma só cor de destaque (`--mark`, vermelho de revisor) para ação, item atual e erro. Na comparação, o original fica na margem com fio vermelho, como nota de revisor. O documento do PDF continua preto no branco.
- **Sessão no front** (`src/app/session/`): o cookie é invisível para scripts; o serviço `Session` só acompanha o que a API diz (`checking`, `unreachable`, `signed-out`, `signed-in`, `locked`, `leaving`). Esconder a página protege de quem olha a tela; os dados são protegidos pela API.
  - **Sem rota de entrada:** sem sessão, o `App` mostra `SignIn` no lugar da página, no endereço que a pessoa abriu (descartado: `/entrar?volta=...`, que abriria brecha para redirecionamento malicioso). O `router-outlet` nem existe, então nenhuma página é criada nem pede dados. Só as rotas com `data: { open: true }` (`/convite` e `/recuperar`) abrem sem sessão.
  - **Dois passos** (`Session.step`): senha → código (na primeira vez, com o QR e a chave) → códigos de recuperação, mostrados até "Já guardei os códigos". As outras abas são avisadas já no código, que é quando o cookie muda; se a página aberta é de outra pessoa, ela é destruída nessa hora (`pageIsSomeoneElses`). `second-factor` e `recovery-codes` só apresentam; quem chama a API é o `Session`.
  - **Sessão vencida:** o `sessionInterceptor` segura o pedido recusado com `signed_out`, a página fica escondida (`[hidden]`, não destruída) e a entrada aparece; ao entrar de novo, a página volta como estava e o pedido é reenviado — seguro porque a API recusa antes de fazer qualquer coisa. Envio de arquivos confere a sessão antes (o navegador ainda enviando veria uma conexão quebrada no lugar do `401`).
  - **Se entrar outra pessoa:** a página é destruída (com ela some a pergunta "sair sem salvar?", que poderia cancelar) e o app recarrega do zero; o pedido que esperava nunca é enviado, senão o currículo de uma seria salvo na conta da outra. O mesmo vale entre abas (`BroadcastChannel`, porque todas dividem o cookie): sair numa tranca as outras; outra pessoa entrando as recarrega.
  - **Sair** passa pela pergunta de alterações não salvas, espera a API encerrar a sessão e recarrega; se a API não responder, avisa que a sessão continua aberta.
  - **Minha conta** (`account/`, rota `/conta`): a página chama a API e mostra uma mudança por vez (`change`), então só há um lugar para digitar a senha; `confirm-form` e `change-password` só apresentam, e o de confirmação limpa senha e código depois de enviar. Reaproveita `second-factor` e `recovery-codes` da entrada, e as regras de senha nova (`session/new-password-rules.ts`). Depois da exclusão, `Session.end()` limpa todas as abas.
  - **Convite e recuperação** (`session/new-password`, a mesma página para `/convite#CÓDIGO` e `/recuperar#CÓDIGO`): o código sai da barra de endereço ao abrir; mostra o e-mail convidado, pede a senha duas vezes (um erro de digitação trancaria a conta), grava e segue para o segundo passo.
- **Telas, nesta ordem:** histórico de vagas (lista + detalhe com ajustado × original) ✅ → nova vaga ✅ → currículo base (importação + editor) ✅.
  - **Busca no histórico** (`jobs/search.ts`): filtra no navegador por título, empresa ou link, todas as palavras em qualquer ordem, sem diferenciar maiúsculas nem acentos, mantendo a ordem. Sem rota nova: `GET /api/jobs` já traz a lista inteira e um histórico pessoal é pequeno (se crescer muito, aí vale paginar/buscar na API).
  - Rotas: `/vagas` e `/vagas/:id` (lazy, `:id` chega como `input` via `withComponentInputBinding`); `/` e caminhos desconhecidos vão para `/vagas`.
  - **PDF do currículo ajustado** (`/vagas/:id/curriculo/:tailoredId`, link "Baixar PDF" no detalhe): página só com o documento (uma coluna, texto preto, títulos padrão — o que os ATS leem melhor) e `window.print()`; o PDF sai do "Salvar como PDF" do navegador, com texto selecionável. Escolhido no lugar de gerar o PDF no Go: sem biblioteca nova, sem layout desenhado em código. O CSS `@media print` esconde barra e cabeçalho do app; o título da página (`Currículo - Nome - Empresa`) vira o nome sugerido do arquivo. Os títulos das seções têm botão português/inglês, porque a API não guarda o idioma da vaga. Links só `http(s)`. `@page` (em `styles.css`) declara as caixas de margem vazias para o navegador não imprimir título, data/hora e endereço (Chrome/Edge 131+; em outro navegador, desmarcar "Cabeçalhos e rodapés").
  - Detalhe: cada TailoredResume é comparado com a **ResumeVersion usada** (`GET /api/resume/versions/{n}`), highlight a highlight pelo `source` (`jobs/compare.ts`); experiências casam por posição (a verificação de Fabrication garante a ordem). Se o original não carrega, o ajustado aparece mesmo assim. Cada par tem a **diferença palavra a palavra** (`jobs/word-diff.ts`, maior subsequência comum de palavras, sem diferenciar maiúsculas): palavras acrescentadas em `<ins>` no ajustado, retiradas em `<del>` no original; sem nenhuma palavra em comum (tradução), nada é marcado. Abaixo, "Termos da vaga" (`jobs/coverage-panel`) mostra a cobertura, com o lembrete de só acrescentar ao base o que for verdade; o × ao lado de um termo que o base não tem o esconde em todas as vagas ("Termos ignorados" traz de volta). Depois de salvar, o detalhe é recarregado com `reload()` (status `reloading`, a tela não pisca).
  - **Carta de apresentação** (`jobs/cover-letter-panel`, apresentação): no detalhe, abaixo do ajustado; "Escrever carta" pede a carta do ajustado mostrado, trava o botão na espera e recarrega o detalhe; a carta aparece em parágrafos com "Copiar" (Clipboard API; se o navegador recusar, avisa para selecionar à mão) e o custo; "Escrever outra" pergunta antes (custa de novo). Erros: `fabrication` com as violações, `letter_failed`, os do Claude.
  - **Chat** (`jobs/chat-panel`, apresentação): no detalhe, abaixo da carta; transcrição em texto, perguntas prontas, campo com Signal Forms e o limite da API, "Tentar de novo" depois de uma falha (a pergunta fica), "Nova conversa" (obrigatória no limite) e o custo da conversa (`describeChat`). A página guarda a conversa por ajustado (pelo id: recarregar depois da carta não apaga), descarta resposta que chega depois de trocar de ajustado e manda a conversa inteira a cada pergunta.
  - **Acréscimos** (`jobs/additions-panel`, apresentação): abaixo do chat quando há sugestões; cada uma com caixa de seleção e texto editável, o que o Owner não mencionou começa desmarcado e avisado; depois de salvar, "Gerar de novo para esta vaga" (clique separado, porque custa) reenvia o link com o texto da vaga já usado. Mensagens de erro da geração em `jobs/job-errors.ts`, comuns à nova vaga.
  - Nova vaga (`/vagas/nova`, antes de `/vagas/:id` nas rotas): link validado no front com a mesma regra (`httpUrl`); campo de texto colado aparece por botão ou quando a API responde `job_unreadable`; espera com aviso (~1 min) e botão travado para não enviar duas vezes; sucesso leva ao detalhe; cada `code` de erro vira uma mensagem em português, com os `details` listados. Primeiro formulário com **Signal Forms** (`form`, `[formField]`, `submit`) — o atributo `name` é definido pela diretiva (NG8022). "Tirar dúvidas antes" mostra as perguntas do Claude como parte do mesmo formulário (`applyEach`), com o custo; elas valem só para o link e o texto com que foram feitas (mudar um deles as esconde e não as envia), e resposta em branco não vai.
  - Currículo base (`/curriculo`): carrega a versão ativa (404 = começa vazio); editor com Signal Forms sobre um modelo editável (`resume/editable.ts`: `endDate` de experiência vazio = emprego atual, porque campo não guarda `null`; ao salvar, texto aparado e **itens em branco descartados** — um highlight vazio viraria "fato"); regras em `resume/resume-schema.ts` espelham o `Validate()` do domínio (a API valida de novo e seus `details` aparecem). Importação: até 5 arquivos de 10 MiB conferidos antes do envio; o rascunho substitui o editor com o aviso "nada foi salvo" e os `problems`; erros 415/422/413/502 viram mensagens. Adicionar/remover itens = alterar o signal do modelo; o formulário acompanha. **Alterações não salvas:** o formulário é comparado com a última versão carregada/salva, as duas por `fromEditable` (`sameResume`: espaço e item em branco não contam, rascunho importado conta; o `dirty()` do Signal Forms não serve porque a importação troca o modelo por código); `unsavedChangesGuard` (`shared/unsaved-changes.ts`, `canDeactivate` da rota) pergunta com `window.confirm` antes de trocar de tela, `beforeunload` antes de fechar/recarregar a aba, e a barra de salvar mostra "Alterações não salvas".
- **Formulários:** Signal Forms (`form`, `[formField]`, `applyEach`, `submit`), estáveis na 22 — escolhidos no lugar de Reactive Forms por manterem tudo em signals; listas são arrays do modelo.
- **Testes:** Vitest (`ng test`), TDD também no front: serviços com `HttpTestingController`, componentes pelo que aparece na tela. Sem e2e por enquanto.
- **Tipos da API** escritos à mão em `api.models.ts`, espelhando o JSON deste arquivo.
- **Interface em português**, código em inglês, sem i18n.

## Comandos

Executar a partir de `curriculum-sender-api/`:

```powershell
go test ./...                          # testes unitários
go test -tags=integration ./...        # testes de integração (requer Postgres em DATABASE_URL_TEST)
go vet ./...
gofmt -l .
go run ./cmd/api                       # requer DATABASE_URL
```

O Go não lê `.env` sozinho. Para carregar o `.env` na sessão do PowerShell antes do `go run`:

```powershell
Get-Content .env | Where-Object { $_ -match '^\s*[^#\s].*=' } | ForEach-Object { $k, $v = $_ -split '=', 2; Set-Item "env:$($k.Trim())" $v.Trim() }
```

**Windows com Smart App Control ligado:** o Windows bloqueia os executáveis não assinados que o
`go test` compila ("An Application Control policy has blocked this file"), em qualquer pasta —
trocar `GOTMPDIR` não resolve de forma confiável. Rode os comandos Go pelo **WSL (Ubuntu)**, que
enxerga o mesmo código em `/mnt/c/...` e não passa pelo Smart App Control:

```powershell
wsl --cd C:\Users\guilherme\Desktop\projetos\curriculum-sender\curriculum-sender-api sh scripts/test.sh
```

`go vet ./...`, `gofmt -l .`, `go build` e `go run ./cmd/api` funcionam direto no Windows (só os binários de teste são bloqueados). Por isso a API roda no Windows e alcança o Postgres em `localhost`.

Os testes de integração rodam no WSL, que enxerga o Postgres do Windows em `localhost` graças ao
*networking mirrored* (`networkingMode=mirrored` em `%UserProfile%\.wslconfig`, já ativado nesta máquina).
Eles leem `DATABASE_URL_TEST` do `.env`:

```powershell
wsl --cd C:\Users\guilherme\Desktop\projetos\curriculum-sender\curriculum-sender-api sh scripts/test.sh integration
```

O `scripts/test.sh` lê o `DATABASE_URL_TEST` do `.env` sozinho. **Não monte o comando com aspas aninhadas no Windows PowerShell 5.1**: ele remove aspas internas ao chamar programas externos (ex.: `tr -d "\r"` chega ao `sh` como `tr -d \r`, que apaga as letras "r" da URL).
O teste contra a **API real do Claude** (custa tokens, poucos centavos por execução) lê `ANTHROPIC_API_KEY`/`ANTHROPIC_MODEL` do `.env` — ou usa o login do `ant auth login`:

```powershell
wsl --cd C:\Users\guilherme\Desktop\projetos\curriculum-sender\curriculum-sender-api sh scripts/test.sh llm
```

Para o Claude: no Bash deste projeto, rode `wsl.exe --cd "C:/Users/guilherme/Desktop/projetos/curriculum-sender/curriculum-sender-api" sh scripts/test.sh [integration]`. O modo `llm` só com o OK do usuário (gasta dinheiro dele).

Front, a partir de `curriculum-sender-front/` (roda direto no Windows):

```powershell
npm ci                      # instala exatamente o package-lock.json, sem scripts
npm audit                   # vulnerabilidades conhecidas
npx ng test --watch=false   # testes (Vitest)
npx ng build                # build de produção, com CSP
npx ng serve                # http://localhost:4200, /api vai para a API em :8080
npm run build:api           # build de produção copiado para a API: depois `go run ./cmd/api` serve tudo em :8080
```

**CI** (`.github/workflows/ci.yml`, a cada push na `main` e em pull request): gofmt, vet, testes unitários + integração (Postgres descartável do próprio job), `govulncheck`; `npm ci`, `npm audit`, `ng test`, `ng build`. Segurança: token só de leitura, actions fixadas por SHA de commit (tag pode ser movida), `persist-credentials: false`, nenhum segredo, nunca o modo `llm`. **Dependabot** (`.github/dependabot.yml`, semanal): pull requests para Go, npm e actions (atualiza o SHA fixado e o comentário da versão), minor/patch agrupados, `cooldown` de 7 dias (versão nova só é proposta depois de uma semana pública — pacote sequestrado costuma ser retirado antes; correção de segurança ignora o prazo), majors do Angular fora (exigem `ng update`). Nada é mesclado sozinho: o CI testa e o Owner decide. Atualização manual de action: pegar o SHA da nova tag com `git ls-remote` e trocar SHA + comentário.

Antes de considerar uma tarefa concluída: `gofmt`, `go vet` e `go test ./...` passando (e, no front, `ng test`, `ng build` e `npm audit`).

## Fluxo de trabalho com o Claude

1. Discutir/planejar a funcionalidade e os termos do domínio envolvidos.
2. Escrever o teste que falha e rodá-lo para confirmar a falha.
3. Implementar o mínimo para passar.
4. Refatorar mantendo os testes verdes.
5. Um commit pequeno por passo coerente.
6. Ao fechar cada parte: atualizar "Estado do projeto" abaixo e **sempre sugerir novas adições** (com o porquê), mesmo sem pedido — o Owner escolhe; nada é implementado sem o OK dele.

## Estado do projeto

Atualizado em 2026-12-28 (entrega 8, a última do login). O detalhe de cada parte está nas seções acima; aqui fica o mapa.

### Feito

| Parte | Como foi implementado | Commits |
|---|---|---|
| Currículo base e versões | Domínio `resume` (ResumeVersion imutável), JSON único em `resumejson`, Postgres com migrations embutidas, `PUT/GET /api/resume`, `GET /api/resume/versions/{n}` | a419b05, 134e1c9, 0f3584f |
| Verificação de invenção | `tailoring.DetectFabrication`: 7 regras no domínio (estrutura, origem dos highlights, números, skills, identidade/idiomas, termos e links da vaga), testadas com mutação | 1e13f3f, a869630 |
| Leitura da vaga | `job` (link normalizado, UUID), fetcher HTTP com `x/net/html`, limites, guarda contra SSRF, ignora texto escondido | 628ea5f, 87cb71f, a869630 |
| Ajuste com o Claude | `llm.Claude` (SDK oficial, saída estruturada, esforço `high`, fallback só nos modelos que aceitam, URL fixa da API); `TailoringService` com 1 nova tentativa | bb0fcd7, 492a0ba, a869630 |
| Histórico de vagas | `tailored_resumes`, `/api/jobs` com `code` estável nos erros | 7b7bd30, 20d1631 |
| Importação PDF/DOCX | PDF direto ao Claude, DOCX lido em Go (stdlib), rascunho com `problems`, nada salvo | f822b8f |
| Segurança da API | Só `127.0.0.1`, checagem de `Host`, CSRF da stdlib, cabeçalhos, limites de corpo/tempo | 87cb71f |
| Front | Angular 22 zoneless: histórico + comparação ajustado × original, nova vaga, editor/importação do currículo, PDF pelo navegador | 448ac37 → 084042f |
| Segredos no Claude Code | `.claude/settings.json` nega ler/editar `.env` | 299a3ff |
| CI e Go corrigido | GitHub Actions com os mesmos checks do "concluída" + `govulncheck`; `toolchain go1.26.12` e `x/net` 0.64.0 (o scan achou vulnerabilidades chamadas pelo código na 1.26.1) | 7b08b83, 93a8497 |
| Dependabot | Go, npm e actions semanais, agrupados, com espera de 7 dias contra pacote sequestrado | 0a1b733 |
| Front em camadas e novo visual | `shared/ui`, editor do currículo em seções por `FieldTree`, `@layer` no CSS, visual "prova de gráfica" | 6dc9aed |
| Conferir a chave sem gastar | `GET /api/llm/status` (`Models.Get` do modelo configurado, erros pelo `classify`); aviso na nova vaga; conferido com a chave real (`200`) e com uma inválida (`503 llm_auth`) | 9754aea, 036d307 |
| Aviso de alterações não salvas | `sameResume` + guarda `canDeactivate` + `beforeunload` em `/curriculo` | 63548b8 |
| Cobertura da vaga | `tailoring.NewCoverage` (reaproveita a extração de termos da regra 7), `coverage` no detalhe da vaga, painel "Termos da vaga" no front; conferido com a vaga real | 5eac006 |
| Chave ausente com `llm_auth` | `classify` reconhece o erro de credencial ausente do SDK; `Check` na subida com aviso no log; conferido com uma API sem credencial (`503 llm_auth`) | 1f38687 |
| API só em `127.0.0.1` de verdade | O servidor usava `":"+porta` e escutava em todas as interfaces (visto no `netstat`); agora usa o endereço de `HTTP_HOST`, e `cmd/api/main_test.go` testa o endereço e os timeouts de `newServer` (o `":"+porta` de volta reprova os três casos) | 08f4058, 01f9871 |
| SECURITY.md | Aviso de falha em particular (*private vulnerability reporting* do GitHub), o que esperar, o que conta como falha pelo modelo de ameaça; link no README | 781fbd1 |
| Backup | `pg_dump`/`pg_restore` documentados no README (sem código: escolhido no lugar de exportar JSON, que não restaura); conferido restaurando no banco de teste (mesmas linhas, mesmo hash); `*.dump` no `.gitignore` | e185d3c |
| Diferença palavra a palavra | `wordDiff` puro com testes; `<ins>`/`<del>` por template no `tailored-view`; conferido com a vaga real | 2e60ed3 |
| Ignorar termos da cobertura | `tailoring.IgnoredTerms`, migration 0004, `GET/PUT /api/coverage/ignored-terms`, × no painel e lista para devolver; gravação conferida numa API ligada ao banco de teste (incl. `415` e `403` cross-site) | cf9e583 |
| Busca na lista de vagas | `searchPostings` puro com testes, campo na lista com "N de M" e "Limpar busca"; no navegador, sem rota nova; conferido com a vaga real | 3b04c99 |
| Modelo inexistente com `code` próprio | A Anthropic responde `404 not_found_error` ("model: <nome>") — visto ao vivo com um modelo inventado, consulta gratuita; `classify` → `upstream.ErrModelUnknown` → `503 llm_model_unknown`; mensagem no front manda conferir o `ANTHROPIC_MODEL` | 154d192 |
| Custo por geração | `llm.usageOf` + tabela de preços (`pricing.go`), soma das tentativas no `TailoringService`, migration 0005, `usage` no detalhe e linha "Custo estimado" no front; vagas antigas ficam sem custo | 408eb0c |
| Pronto para modelos depois do 5.5 | *Fallback* para Opus/Sonnet 5.6 e Fable 5; schema na ordem escrita (highlight `{text, source}`), conferido no corpo enviado e com mutação; só `end_turn` é lido (`schema_enforcement_failed` vira `tailor_failed`) | 64b1c9e |
| Custo da importação e total do mês | `usage` em pacote próprio; `Converter` devolve o uso, migration 0006 (`import_usages`), `GET /api/usage/monthly` (UTC), custo no aviso da importação e gasto do mês na lista de vagas; conferido com o banco real (vaga antiga = custo desconhecido) | 7c865d2, 881a4ba, 7a7516a |
| Carta de apresentação | Domínio `CoverLetter` + `DetectLetterFabrication` (parágrafos com origem), `llm.WriteCoverLetter` (schema com o texto antes das origens), `CoverLetterService` com 1 nova tentativa, migration 0007, rota `POST .../cover-letters`, carta no detalhe e no gasto do mês, painel com Copiar no front; conferido na tela e com `404`/`415`/`403` na API real, gerada ao vivo com o Haiku 5.5 (6 parágrafos, US$ 0,0034) | 3c78954, 4841b32, 9153145, b8dc80b |
| Chat sobre o ajuste | `ValidateChat` + port `Explainer`, `ChatService` (reaproveita a busca do ajustado da carta), `llm.Explain` (turnos de verdade, dados no primeiro turno, texto simples, esforço `medium`; `ask` virou `send` com parâmetros), migration 0008 (`chat_usages`), rota `POST .../chat`, painel no front; conferido na tela e com `422`/`403` na API real, e com uma pergunta ao vivo no Haiku 5.5 (US$ 0,0018) | 26139ee, 1243786 |
| Projetos no currículo | `projects` no schema (base e ajustado), `checkProjects` com a mesma regra de highlights das experiências, cobertura, carta citando projetos (`HighlightRef.Section`), prompts e importação; editor (`project-fields`, `highlight-fields` comum às experiências), comparação e PDF; conferido na tela com dados simulados, falta ao vivo com o Claude | 522afdc, 4278fb0 |
| Acrescentar fatos pelo chat | `Additions`/`ExperienceRef` no `resume`, `ReviewProposal` no `tailoring`, chat com saída estruturada, `POST /api/resume/additions`, painel de acréscimos com "Gerar de novo"; conferido na tela com resposta simulada, falta ao vivo com o Claude | 2a500ec, c255b3d |
| Perguntas antes de gerar | `Guidance` no domínio (tratada como texto não confiável na verificação), `QuestionService`, `llm.AskQuestions` (saída estruturada, esforço `medium`), migration 0009, rota `POST /api/jobs/questions`, perguntas na nova vaga; conferido na tela com resposta simulada e com `415`/`403`/`422` na API real, e com uma rodada ao vivo no Haiku 5.5 (4 perguntas, 9 s, US$ 0,0011), que levou a proibir perguntas sobre fatos; repetida com a mesma vaga, as 4 foram só sobre escolhas (US$ 0,0009) | 2d2bebe, c3d9b07, 680b76f |
| Go servindo o front | Pacote `web` (`embed` + fallback do SPA + CSP do front a partir do `<meta>` do build), `Config.Front` no roteador (mesmas travas de `Host`/cabeçalhos), `npm run build:api`; conferido no navegador em :8080 sem violação de CSP | f11d485 |
| Licença | MIT (`LICENSE`, copyright Guilherme Costa), citada no README | 3f60f72 |
| Revisão de segurança do login | Skill `security-audit`, modo de revisão de mudança (uma leitura, sem executar ataques, pelo mesmo agente que escreveu o código): nenhum acesso indevido; corrigidos a fila de senhas sem limite e o pedido de backup que nunca apareceria depois da 0010, os dois com teste que falhou antes. O resto ficou nas entregas 5, 6 e 8 | ee40726, 026842a |
| Login exigido, telas de entrar e de convite | `identify` pela sessão (sem `Config.Owner` nem `Sole`), rotas de convite, `Session` + interceptor + abas no front; conferido com PostgreSQL, por mutação e no navegador com um esquema de teste (convite, senha fraca, sessão vencida no meio da edição, outra pessoa entrando, duas abas, Voltar depois de sair) | cbf9e8e, 7119afa |
| Entrar, sair e sessões | `SessionService`, migration 0012 (`sessions`, `security_events`), `/api/session`, limite de hashes simultâneos; conferido do convite à saída com PostgreSQL e por mutação (8 proteções retiradas, todas acusadas; o teste de tentativas simultâneas precisou ser reforçado). | 06fc7e7 |
| Segundo fator e recuperação | Domínio `SecondFactor`/`Challenge`/`RecoveryLink`, `secretbox` (AES-256-GCM), `qrcode`, migration 0013 (encerra as sessões existentes), rotas `/api/session/code` e `/api/recovery`, `accounts recover`/`new-key`, telas; conferido com PostgreSQL, por mutação (14 proteções retiradas) e no navegador com um esquema de teste | 30b3114, 3256264 |
| Contas, senha e convite | Domínio `account`, `AccountService`, `password.Argon2id`, migration 0011, comando `cmd/accounts`; conferido com mutação (validade, uso único, senha fraca, HTTPS) e com o comando real num schema de teste | 40b36e9 |
| Minha conta e exclusão | `ProfileService`, migration 0015, sete rotas em `/api/account`, página `/conta` (link no e-mail do cabeçalho); conferido com PostgreSQL (nenhuma linha do Owner em nenhuma tabela com `owner_id`, dados do outro intactos), por mutação (20 proteções retiradas, todas acusadas depois de reforçar 3 testes) e no navegador com um esquema de teste, da troca de senha à exclusão | db04b97, a64894f |
| Proxy, revisão de segurança e guia de publicação | `TRUSTED_PROXY`, testado com um proxy HTTPS de verdade em Go. Revisão das entregas 5 a 7 com o roteiro da skill `security-audit` (uma leitura, sem executar ataques, pelo mesmo agente que escreveu o código): nenhum acesso indevido; corrigidos, com teste que falhou antes, a senha certa repetida enchendo a fila, os códigos do aplicativo novo que não contavam e as senhas erradas escondendo os outros acessos. `docs/publicar.md`; 15 proteções retiradas por mutação, todas acusadas (o teste do proxy precisou ser reforçado) | 45eb3b7, b0490d9 |
| Limite mensal por Owner | `usage.Budget`, `Meter` na frente do Claude, `llm_calls` (migration 0014), `accounts limit`, gasto × limite na lista de vagas; conferido com PostgreSQL e um Claude falso, por mutação (11 proteções retiradas, todas acusadas) e no navegador (duas chamadas juntas, pedido cancelado, limite atingido) | 12ee596, 058a79f |
| Owner em todas as tabelas | Pacote `owner`, migration 0010 (dados antigos vão para um primeiro Owner), `asOwner` + RLS, `CheckRole` na subida, backup confirmado por nome; testes com dois Owners em cada rota e mutação das duas barreiras; CI com usuário comum do banco | be9802c |
| README na raiz | Para quem clona: o que faz, a garantia de "nunca inventa", requisitos e custo, instalação (banco, `.env`, `ant auth login`, API, front), segurança, testes. Detalhes ficam aqui no CLAUDE.md, o README aponta para cá | 8614970 |
| Erros do Claude legíveis | Domínio `upstream` (4 tipos), `llm.classify`, `503` com `code` próprio, mensagens em português compartilhadas no front (`api/llm-errors.ts`) | 4ea5b13 |

Fluxo real conferido: importação → salvar → vaga real → currículo ajustado sem violações → PDF (com Claude Haiku 5.5).

### Falta (já decidido, ainda não feito)

- **`SECOND_FACTOR_KEY` no `.env`:** criar com `accounts new-key` antes de subir a versão nova; sem ela a API não sobe.
- **Convite do dono da instalação:** no banco real falta subir a versão nova (migrations 0013 a 0015) e aceitar um convite `--existing-data`; até lá, os dados antigos não aparecem para ninguém.
- **QR num celular de verdade:** os testes comparam o desenho com a matriz da biblioteca; nenhum aplicativo real leu o código ainda.
- Safari pode recusar o cookie `Secure` em `http://localhost` (não testado; Chrome/Edge aceitam).
- **Publicação de verdade:** o guia não foi seguido num servidor. O serviço do systemd passou no `systemd-analyze verify` (WSL) e o build para Linux funciona; Caddy, nginx, firewall e os comandos do servidor não foram executados.
- **Backup depois da migration 0010:** o comando novo (usuário `postgres`) e a restauração de um dump com RLS ainda não foram testados.
- **Responsabilidade do Owner:** chave só deste projeto, com limite de gasto no Console; fazer o backup (README → Backup) e guardá-lo fora da máquina; ligar o *private vulnerability reporting* no GitHub (Settings → Security) quando o repositório ficar público — sem isso o botão do SECURITY.md não aparece.
- Não testados: ajuste, carta e importação com projetos no Claude real; o chat sugerindo acréscimos com o Claude real; uma geração ao vivo com respostas às perguntas, Opus/Sonnet ao vivo (só Haiku; os 5.6 só com servidor falso), a caixa de impressão em navegadores além do Chrome/Edge.
- Fora do escopo por enquanto: acompanhamento de candidatura; DOCX do ajustado; geração assíncrona (estudo futuro).

### Planejado: login e vários Owners (as 8 entregas feitas)

Decisões nas ADRs 0002 (Owners por convite), 0003 (senha, sessão, segundo fator) e 0004 (isolamento no PostgreSQL).

| # | Entrega | Detalhes decididos |
|---|---|---|
| 1 ✅ | Owner em todas as tabelas (feito; banco real migrado em 2026-12-26: ensaio numa cópia com mesmas linhas e mesmo hash, e a API confere) | Filtro obrigatório no Go + *Row-Level Security*; testes com dois Owners em cada rota (dado alheio = `404`). Ensaiar a migration numa cópia do banco; com dados antigos, a API se recusa a aplicá-la até uma variável de ambiente confirmar o backup. Os dados vão para um Owner ainda sem conta |
| 2 ✅ | Contas, senha e convite | Comando no servidor (sem tela de administração): link de uso único, 48 h; `--existing-data` liga o convite aos dados antigos; também desativa contas. Argon2id (`golang.org/x/crypto`); senha de 12+ caracteres, sem regra de composição, lista local de senhas comuns |
| 3 ✅ | Entrar, sair e sessões | Cookie `HttpOnly`/`Secure`/`SameSite`, só o hash no banco; 7 dias sem uso ou 30 no total; espera crescente a partir de 5 erros (até 15 min, por e-mail + endereço, com teto por endereço), nunca bloqueio; mensagem única de erro; registro de segurança por 90 dias, sem segredos nem currículo |
| 4 ✅ | Telas de entrar e aceitar convite | Todas as rotas protegidas; sessão vencida abre a entrada por cima da página, sem perder o digitado; se entrar outra pessoa, a página é limpa antes |
| 5 ✅ | Segundo fator e recuperação | TOTP obrigatório, segredo cifrado com chave do ambiente, 10 códigos de recuperação, limite próprio de tentativas; QR code gerado na API (biblioteca pequena, a revisar), nunca por site externo. Link de recuperação pelo comando, 1 h, encerra as sessões; zerar o segundo fator é opção separada. IPv6 contado também por /48 |
| 6 ✅ | Limite mensal do Claude | US$ 1 por Owner, ajustável pelo comando, conferido antes de cada chamada; uma chamada por vez por Owner; preço desconhecido = recusada |
| 7 ✅ | "Minha conta" e exclusão | Senha, segundo fator, sessões, acessos recentes, gasto; ações sensíveis pedem a senha de novo; exclusão apaga tudo do Owner (backups antigos à parte) |
| 8 ✅ | Revisão de segurança e guia de publicação | Proxy com HTTPS (ex.: Caddy) na frente; endereço informado pelo proxy só vale se configurado — sem isso, ~20 erros de um estranho fazem todos esperarem para entrar |

### Sugestões de novas adições

Em ordem do que eu faria primeiro; cada uma passa pelo fluxo acima (teste antes, revisão de segurança).

1. **Build do binário no CI** — o CI já roda `ng build`; mais um passo com `npm run build:api` + `go build` publicaria o binário completo (front embutido) como artefato do job, pronto para baixar e rodar em outra máquina.
2. **Capturas de tela no README** — mostrar o editor, a comparação ajustado × original e o PDF ajuda quem chega pelo GitHub a entender o projeto em segundos (com um currículo fictício, nunca o real).
3. **e2e com Playwright** — o fluxo completo com um Claude falso.
4. **Tema escuro** — os tokens já isolam as cores; um bloco `@media (prefers-color-scheme: dark)` na camada `tokens` trocaria a paleta inteira (tinta clara sobre papel escuro) sem tocar em componente.
5. **Testes visuais** — com o Playwright (sugestão do e2e), capturas das telas comparadas a cada mudança pegariam regressão de estilo, que os testes atuais (pelo texto e pela estrutura) não pegam.
6. **Exportar JSON legível** — além do `pg_dump` (binário, só o Postgres lê), um `GET /api/export` com todas as versões e vagas em JSON daria ao Owner os próprios dados num formato que qualquer ferramenta abre; restaurar a partir dele seria outra fatia.
7. **Aviso perto do limite de gasto** — a tela já mostra "US$ X de US$ Y" e avisa quando acaba; um aviso a partir de, por exemplo, 80% evitaria a surpresa no meio de uma candidatura.
8. **Carta editável antes de copiar** — hoje a carta é copiada como veio; um campo para o Owner ajustar o tom antes de copiar (sem salvar a versão editada, que deixaria de ser verificada) ou, salvando, marcada como "editada pelo Owner".
9. **Carta no PDF** — a mesma página de impressão do currículo ajustado com a carta numa página anterior, para quem envia tudo num arquivo só.
10. **Mostrar as respostas no detalhe da vaga** — elas já ficam salvas com o ajustado; uma linha "Você pediu: ..." ao lado da comparação lembraria por que esta versão ficou assim, útil com várias versões da mesma vaga.
11. **Aviso de fato novo na resposta** — conferir a resposta contra o base antes de gerar (mesma extração de termos da regra 7, sem LLM) e avisar "Kafka não está no seu currículo base", evitando pagar uma geração que seria recusada.
12. **Botão no navegador para enviar a vaga aberta** — um favorito que leva o link e o texto selecionado (depois do `#`) para a nova vaga, para sites que não deixam ler o link, sem robô nem senha guardada.
13. **Listar contas no comando** — `accounts list` com e-mail, situação e convites pendentes; hoje só dá para ver isso direto no banco.
14. **Baixar meus dados antes de excluir** — um botão ao lado da exclusão com tudo em JSON (o `GET /api/export` da sugestão 6); hoje quem exclui só pode guardar os PDFs, um a um.
15. **Aviso antes de a sessão vencer** — com o prazo de 30 dias chegando, um aviso no topo ("sua sessão termina hoje") evitaria a interrupção no meio de uma geração.
16. **Rascunho do currículo guardado no navegador** — hoje fechar a aba perde o que não foi salvo; como deixaria dados pessoais no navegador depois de sair, só valeria com escolha explícita da pessoa.
17. **Chat acrescentando a um projeto** — hoje ele só propõe highlights para experiências; a mesma referência por nome serviria para projetos já cadastrados.
18. **Modelo de ameaças (`THREAT-MODEL.md`)** — quem são os atacantes e o que precisa valer sempre; a skill `security-audit` lê esse arquivo e para de apontar o que já foi decidido. Claude faz o rascunho, o Owner corrige.
19. **Revisão independente antes de publicar** — a do login foi feita por quem escreveu o código; outra pessoa ou um agente sem este histórico veria o que passou batido.
20. **Trocar a `SECOND_FACTOR_KEY` sem reiniciar todos** — um comando que decifra com a chave antiga e cifra com a nova; hoje trocar a chave obriga cada pessoa a configurar de novo.
21. **Aviso com poucos códigos de recuperação** — "Minha conta" já mostra quantos restam; falta avisar na hora de entrar com um deles, sem depender de a pessoa abrir a página.
22. **Teto por chamada** — estimar o custo máximo antes de enviar (contagem de tokens, gratuita na API) e recusar o que não cabe no que resta do mês; hoje a última chamada pode passar do limite.
23. **Gasto de todos no comando** — `accounts usage` com o gasto do mês e o limite de cada conta, para quem paga a chave acompanhar sem abrir o banco.
24. **Encerrar uma sessão específica** — a lista mostra todas, mas só dá para encerrar as outras de uma vez; útil para quem usa vários aparelhos.
25. **Nome do navegador na lista de sessões** — "Chrome no Windows" é mais fácil de reconhecer que um endereço; guardaria um dado a mais, então só o nome resumido, nunca o `User-Agent` inteiro.
26. **Ensaio da publicação** — seguir `docs/publicar.md` numa máquina virtual e corrigir o que falhar, antes de um servidor com dados reais.
27. **Backup automático no servidor** — um timer do systemd com `pg_dump` criptografado e enviado para fora, com aviso quando falhar; hoje depende de alguém lembrar.
28. **Aviso de entrada nova** — mostrar ao entrar "último acesso: ontem, de outro endereço"; hoje um acesso estranho só aparece para quem abre "Minha conta".
