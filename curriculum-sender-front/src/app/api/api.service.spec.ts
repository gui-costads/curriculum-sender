import { TestBed } from '@angular/core/testing';
import { HttpErrorResponse, provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { firstValueFrom } from 'rxjs';
import { ApiService, apiError } from './api.service';
import { JobPostingDetail, JobPostingList, Resume, ResumeVersion } from './api.models';

// HttpTestingController replaces the network: the test sees each request the
// service makes and answers it by hand. No server, no I/O.
describe('ApiService', () => {
  let api: ApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    api = TestBed.inject(ApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify()); // no unexpected or unanswered requests

  it('sends passwords and invitation codes in the body, never in the address', async () => {
    const signIn = firstValueFrom(api.signIn('ada@example.com', 'pass'));
    let req = http.expectOne({ method: 'POST', url: '/api/session' });
    expect(req.request.body).toEqual({ email: 'ada@example.com', password: 'pass' });
    req.flush({ email: 'ada@example.com' });
    expect(await signIn).toEqual({ email: 'ada@example.com' });

    const reset = firstValueFrom(api.resetPassword('SECRET', 'p'));
    const sent = http.expectOne({ method: 'POST', url: '/api/recovery/accept' });
    expect(sent.request.body).toEqual({ token: 'SECRET', password: 'p' });
    sent.flush(null);
    await reset;

    const invited = firstValueFrom(api.getInvitedEmail('SECRET'));
    req = http.expectOne({ method: 'POST', url: '/api/invitation' });
    expect(req.request.body).toEqual({ token: 'SECRET' });
    req.flush({ email: 'ada@example.com' });
    expect(await invited).toBe('ada@example.com');

    const accepted = firstValueFrom(api.acceptInvitation('SECRET', 'pass'));
    req = http.expectOne({ method: 'POST', url: '/api/invitation/accept' });
    expect(req.request.body).toEqual({ token: 'SECRET', password: 'pass' });
    req.flush(null, { status: 204, statusText: 'No Content' });
    await accepted;
  });

  // Free on the API side (no message is generated): proves the key works.
  it('checks that Claude can be called', async () => {
    const result = firstValueFrom(api.checkLlm());

    http.expectOne({ method: 'GET', url: '/api/llm/status' }).flush({ status: 'ok' });

    expect(await result).toBeUndefined();
  });

  it('reads the Claude spend per month', async () => {
    const result = firstValueFrom(api.getMonthlyUsage());
    const month = {
      month: '2026-12',
      generations: 2,
      imports: 1,
      coverLetters: 0,
      chatAnswers: 0,
      questionRounds: 0,
      inputTokens: 13000,
      outputTokens: 4500,
      costMicroUsd: 3550,
      unknownCost: 0,
    };

    http
      .expectOne({ method: 'GET', url: '/api/usage/monthly' })
      .flush({ months: [month], spentMicroUsd: 5, limitMicroUsd: 9 });

    expect(await result).toEqual({ months: [month], spentMicroUsd: 5, limitMicroUsd: 9 });
  });

  it('reads the job terms the coverage ignores', async () => {
    const result = firstValueFrom(api.getIgnoredTerms());

    http
      .expectOne({ method: 'GET', url: '/api/coverage/ignored-terms' })
      .flush({ terms: ['Linkedin'] });

    expect(await result).toEqual(['Linkedin']);
  });

  it('replaces the ignored terms and returns them as stored', async () => {
    const result = firstValueFrom(api.saveIgnoredTerms(['linkedin', 'Estapar']));

    const req = http.expectOne({ method: 'PUT', url: '/api/coverage/ignored-terms' });
    expect(req.request.body).toEqual({ terms: ['linkedin', 'Estapar'] });
    req.flush({ terms: ['Estapar', 'linkedin'] });

    expect(await result).toEqual(['Estapar', 'linkedin']);
  });

  it('lists job postings', async () => {
    const result = firstValueFrom(api.listJobPostings());
    const body: JobPostingList = { jobPostings: [] };

    const req = http.expectOne('/api/jobs');
    expect(req.request.method).toBe('GET');
    req.flush(body);

    expect(await result).toEqual([]);
  });

  it('gets one job posting with its tailored resumes', async () => {
    const result = firstValueFrom(api.getJobPosting('3f1c'));
    const body = { jobPosting: { id: '3f1c' }, tailoredResumes: [] } as unknown as JobPostingDetail;

    http.expectOne({ method: 'GET', url: '/api/jobs/3f1c' }).flush(body);

    expect(await result).toEqual(body);
  });

  // The id comes from the URL the user can type: it must not be able to
  // change the path (e.g. "../resume").
  it('encodes the job posting id in the path', () => {
    api.getJobPosting('../resume').subscribe();
    http.expectOne('/api/jobs/..%2Fresume').flush({});
  });

  it('gets a resume version', async () => {
    const result = firstValueFrom(api.getResumeVersion(2));
    const body = { version: 2 } as ResumeVersion;

    http.expectOne({ method: 'GET', url: '/api/resume/versions/2' }).flush(body);

    expect(await result).toEqual(body);
  });
});

describe('ApiService.writeCoverLetter', () => {
  let api: ApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    api = TestBed.inject(ApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  // An empty JSON body: the API refuses writes that are not JSON (CSRF).
  it('posts an empty JSON body to the tailored resume of the job, ids encoded', async () => {
    const result = firstValueFrom(api.writeCoverLetter('a/1', 't 2'));

    const req = http.expectOne({
      method: 'POST',
      url: '/api/jobs/a%2F1/tailored-resumes/t%202/cover-letters',
    });
    expect(req.request.body).toEqual({});
    req.flush(
      { coverLetter: { id: 'c1', createdAt: '', paragraphs: [] } },
      { status: 201, statusText: 'Created' },
    );

    expect((await result).id).toBe('c1');
  });
});

describe('ApiService.askChat', () => {
  let api: ApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    api = TestBed.inject(ApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  // The API keeps no chat: every question carries the whole conversation.
  it('posts the whole conversation, ids encoded', async () => {
    const messages = [{ role: 'user' as const, text: 'Por que?' }];
    const result = firstValueFrom(api.askChat('a/1', 't 2', messages));

    const req = http.expectOne({
      method: 'POST',
      url: '/api/jobs/a%2F1/tailored-resumes/t%202/chat',
    });
    expect(req.request.body).toEqual({ messages });
    req.flush({ answer: 'Porque a vaga pede Java.', suggestions: [] });

    expect((await result).answer).toBe('Porque a vaga pede Java.');
  });

  // Only the additions go, never the whole resume: an old page cannot
  // overwrite what was edited since.
  it('posts confirmed facts and answers with the new version', async () => {
    const additions = { skills: ['Claude Code'], highlights: [] };
    const result = firstValueFrom(api.addToResume(additions));

    const req = http.expectOne({ method: 'POST', url: '/api/resume/additions' });
    expect(req.request.body).toEqual(additions);
    req.flush({ version: 5 });

    expect((await result).version).toBe(5);
  });
});

describe('ApiService.createJob', () => {
  let api: ApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    api = TestBed.inject(ApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('posts the link as JSON', async () => {
    const result = firstValueFrom(api.createJob({ url: 'https://jobs.example.com/1' }));

    const req = http.expectOne({ method: 'POST', url: '/api/jobs' });
    expect(req.request.body).toEqual({ url: 'https://jobs.example.com/1' });
    req.flush(
      { jobPosting: { id: 'a1' }, tailoredResume: {} },
      { status: 201, statusText: 'Created' },
    );

    expect((await result).jobPosting.id).toBe('a1');
  });

  it('sends the pasted text only when there is some', () => {
    api.createJob({ url: 'https://x.example', description: '   ' }).subscribe();
    expect(http.expectOne('/api/jobs').request.body).toEqual({ url: 'https://x.example' });

    api.createJob({ url: 'https://x.example', description: ' We need Go. ' }).subscribe();
    expect(http.expectOne('/api/jobs').request.body).toEqual({
      url: 'https://x.example',
      description: 'We need Go.',
    });
  });

  it('sends only the questions that were answered', () => {
    api
      .createJob({
        url: 'https://x.example',
        guidance: [
          { question: 'Focus?', answer: ' APIs ' },
          { question: 'Leave out?', answer: '  ' },
        ],
      })
      .subscribe();
    expect(http.expectOne('/api/jobs').request.body).toEqual({
      url: 'https://x.example',
      guidance: [{ question: 'Focus?', answer: 'APIs' }],
    });
  });

  it('asks for the questions about a job', () => {
    api.askJobQuestions({ url: 'https://x.example', description: ' We need Go. ' }).subscribe();
    const req = http.expectOne({ method: 'POST', url: '/api/jobs/questions' });
    expect(req.request.body).toEqual({ url: 'https://x.example', description: 'We need Go.' });
  });
});

describe('apiError', () => {
  it('reads the API error body', () => {
    const err = new HttpErrorResponse({
      status: 422,
      error: { code: 'job_unreadable', error: 'could not read', details: ['status 403'] },
    });
    expect(apiError(err)).toEqual({
      code: 'job_unreadable',
      error: 'could not read',
      details: ['status 403'],
    });
  });

  it('has a generic message when there is no API body (network down, proxy error)', () => {
    expect(
      apiError(new HttpErrorResponse({ status: 0, error: new ProgressEvent('error') })),
    ).toEqual({
      error: 'A API não respondeu.',
    });
    expect(apiError(new Error('boom'))).toEqual({ error: 'A API não respondeu.' });
  });
});

describe('ApiService resume', () => {
  let api: ApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    api = TestBed.inject(ApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('gets the active resume', async () => {
    const result = firstValueFrom(api.getResume());
    http.expectOne({ method: 'GET', url: '/api/resume' }).flush({ version: 3 });
    expect((await result).version).toBe(3);
  });

  it('saves the resume as JSON with PUT', async () => {
    const resume = { name: 'Ada' } as Resume;
    const result = firstValueFrom(api.saveResume(resume));

    const req = http.expectOne({ method: 'PUT', url: '/api/resume' });
    expect(req.request.body).toBe(resume);
    req.flush({ version: 4 });

    expect((await result).version).toBe(4);
  });

  // multipart/form-data with one "files" part per file, as the API expects.
  // The browser sets Content-Type (with the boundary) for FormData itself.
  it('imports files as multipart form data', async () => {
    const pdf = new File(['%PDF-1.7'], 'cv.pdf', { type: 'application/pdf' });
    const docx = new File(['PK'], 'cv.docx');
    const result = firstValueFrom(api.importResume([pdf, docx]));

    const req = http.expectOne({ method: 'POST', url: '/api/resume/import' });
    const body = req.request.body as FormData;
    expect(body).toBeInstanceOf(FormData);
    expect(body.getAll('files').map((f) => (f as File).name)).toEqual(['cv.pdf', 'cv.docx']);
    expect(req.request.headers.has('Content-Type')).toBe(false);
    req.flush({ resume: { name: 'Ada' }, problems: [] });

    expect((await result).resume.name).toBe('Ada');
  });
});
