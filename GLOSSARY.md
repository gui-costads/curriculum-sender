# Curriculum Sender

Ajuste de currículo por vaga: a pessoa mantém um currículo base e, para cada vaga que envia, recebe
uma versão do currículo focada naquela vaga — sem nada inventado.

## Language

**Owner**:
A pessoa dona de um **Resume**, das **JobPostings** que enviou e de tudo o que foi gerado para elas; uma instalação pode ter vários, e nenhum vê os dados de outro.
_Avoid_: User, customer, candidato

**Account**:
O acesso com que um **Owner** entra no sistema; pode estar ativa ou desativada. Cada **Owner** tem uma.
_Avoid_: User, login, perfil

**Invitation**:
Um convite de uso único e com prazo para uma pessoa criar a própria **Account**; não existe cadastro sem ele.
_Avoid_: Cadastro, signup, registro

**Session**:
O período em que um navegador fica conectado a uma **Account**; acaba ao sair, por falta de uso ou por prazo.
_Avoid_: Login, token

**SecondFactor**:
O aplicativo autenticador que prova a posse do celular, além da senha; toda **Account** tem um.
_Avoid_: 2FA, OTP, token

**RecoveryCode**:
Um código de uso único que substitui o **SecondFactor** quando o celular não está à mão.
_Avoid_: Backup code, senha reserva

**Challenge**:
O intervalo curto entre a senha certa e o código do **SecondFactor**; ainda não é uma **Session**.
_Avoid_: Sessão parcial, pré-login

**RecoveryLink**:
Um link de uso único e com prazo para trocar a senha de uma **Account**; pode também remover o **SecondFactor**.
_Avoid_: Reset, invitation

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
Uma vaga enviada pelo **Owner**, identificada pelo seu link normalizado, com título e empresa; para o mesmo **Owner**, dois links para o mesmo anúncio são a mesma **JobPosting**; Owners diferentes têm cada um a sua.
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

**Budget**:
Quanto um **Owner** já gastou com o Claude no mês e o limite que pode gastar; atingido o limite, nada novo é pedido ao Claude até o mês virar.
_Avoid_: Cota, crédito, saldo

**CoverLetter**:
Uma carta de apresentação para uma **JobPosting**, escrita sob demanda a partir de um **TailoredResume** e só com fatos da **ResumeVersion** que ele usou; cada parágrafo cita os highlights em que se apoia. Um **TailoredResume** pode ter várias, e a mais recente é a atual.
_Avoid_: Carta gerada, motivation letter, e-mail de candidatura

**Fabrication**:
Qualquer fato de um **TailoredResume** que não exista no **Resume** (experiência, cargo, data, formação, certificação, skill ou conquista); um **Tailoring** com **Fabrication** é rejeitado.
_Avoid_: Hallucination, invenção (no código)
