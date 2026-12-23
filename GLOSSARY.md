# Curriculum Sender

Ajuste de currículo por vaga: a pessoa mantém um currículo base e, para cada vaga que envia, recebe
uma versão do currículo focada naquela vaga — sem nada inventado.

## Language

**Owner**:
A única pessoa dona de uma instalação do sistema; todo **Resume** e toda **JobPosting** pertencem a ela.
_Avoid_: User, account, customer

**Resume**:
O currículo base do **Owner**, escrito por ele e única fonte de verdade sobre sua trajetória.
_Avoid_: Master CV, perfil, currículo original

**ResumeVersion**:
Um retrato imutável do **Resume** em um momento; cada vez que o **Owner** salva o **Resume**, nasce uma nova **ResumeVersion** e a mais recente é a ativa.
_Avoid_: Snapshot, revisão, histórico

**ResumeDraft**:
Um currículo ainda não confirmado pelo **Owner**, produzido pela importação de arquivos; só vira **ResumeVersion** depois que o **Owner** o revisa e salva.
_Avoid_: Imported resume, pré-currículo

**JobPosting**:
Uma vaga enviada pelo **Owner**, identificada pelo seu link normalizado, com título e empresa; dois links para o mesmo anúncio são a mesma **JobPosting**.
_Avoid_: Job, vacancy, oportunidade

**JobDescription**:
O texto de uma **JobPosting**, obtido lendo o link automaticamente ou colado pelo **Owner** quando a leitura falha; cada **TailoredResume** guarda a **JobDescription** que usou.
_Avoid_: Scraped content, job text

**TailoredResume**:
Uma **ResumeVersion** reescrita para uma **JobPosting**, contendo apenas fatos presentes nela; uma **JobPosting** pode ter vários, e o mais recente é o atual.
_Avoid_: Generated CV, adapted resume, currículo novo

**Tailoring**:
A geração de um **TailoredResume** a partir de um **Resume** e de uma **JobDescription**.
_Avoid_: Generation, adaptação, customização

**Guidance**:
Uma pergunta que o Claude fez antes do **Tailoring** e a resposta do **Owner**. Orienta o que destacar, omitir e o tom; nunca é fonte de fatos — só a **ResumeVersion** é.
_Avoid_: Instruções, contexto extra, fato informado

**Suggestion**:
Um acréscimo ao **Resume** (skill ou highlight) que o Claude propõe no chat a partir do que o **Owner** contou. Só vira fato quando o Owner confirma, numa nova **ResumeVersion**.
_Avoid_: Fato, alteração automática

**CoverLetter**:
Uma carta de apresentação para uma **JobPosting**, escrita sob demanda a partir de um **TailoredResume** e só com fatos da **ResumeVersion** que ele usou; cada parágrafo cita os highlights em que se apoia. Um **TailoredResume** pode ter várias, e a mais recente é a atual.
_Avoid_: Carta gerada, motivation letter, e-mail de candidatura

**Fabrication**:
Qualquer fato de um **TailoredResume** que não exista no **Resume** (experiência, cargo, data, formação, certificação, skill ou conquista); um **Tailoring** com **Fabrication** é rejeitado.
_Avoid_: Hallucination, invenção (no código)
