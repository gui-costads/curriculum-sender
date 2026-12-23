import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { Observable, of, throwError } from 'rxjs';
import { ApiService } from '../../api/api.service';
import { ApiError, ImportResult, Resume, ResumeVersion } from '../../api/api.models';
import { ResumePage } from './resume-page';

const saved: Resume = {
  name: 'Ada',
  headline: 'Dev',
  summary: '',
  contact: { email: 'ada@example.com', phone: '', location: '', links: [] },
  skills: ['Go', 'SQL'],
  experiences: [
    {
      company: 'Acme',
      role: 'Dev',
      startDate: '2022-01',
      endDate: null,
      highlights: ['Built the API'],
    },
  ],
  projects: [],
  education: [],
  certifications: [],
  languages: [],
};

const fail = (status: number, body: ApiError) =>
  throwError(() => new HttpErrorResponse({ status, error: body }));

class FakeApi {
  current: Observable<ResumeVersion> = of({
    version: 3,
    createdAt: '2026-12-10T14:00:00Z',
    resume: saved,
  });
  saveAnswer?: Observable<ResumeVersion>;
  importAnswer: Observable<ImportResult> = of({ resume: saved, problems: [] });
  saved: Resume[] = [];
  imported: File[][] = [];

  getResume() {
    return this.current;
  }
  saveResume(resume: Resume) {
    this.saved.push(resume);
    return this.saveAnswer ?? of({ version: 4, createdAt: '2026-12-12T10:00:00Z', resume });
  }
  importResume(files: readonly File[]) {
    this.imported.push([...files]);
    return this.importAnswer;
  }
}

async function render(api: FakeApi) {
  TestBed.configureTestingModule({
    imports: [ResumePage],
    providers: [{ provide: ApiService, useValue: api }],
  });
  const fixture = TestBed.createComponent(ResumePage);
  await fixture.whenStable();
  const page = fixture.nativeElement as HTMLElement;
  const stable = () => fixture.whenStable();

  const one = <T extends Element = HTMLInputElement>(selector: string) =>
    page.querySelector<T>(selector)!;
  const all = <T extends Element = HTMLInputElement>(selector: string) => [
    ...page.querySelectorAll<T>(selector),
  ];
  const type = async (field: Element, value: string) => {
    const input = field as HTMLInputElement;
    input.value = value;
    input.dispatchEvent(new Event('input'));
    await stable();
  };
  const click = async (selector: string, index = 0) => {
    all<HTMLButtonElement>(selector)[index].click();
    await stable();
  };
  const save = async () => {
    one('form.editor').dispatchEvent(new Event('submit', { cancelable: true }));
    await stable();
  };
  const choose = async (files: File[]) => {
    const input = one('input[type="file"]');
    Object.defineProperty(input, 'files', { value: files, configurable: true });
    input.dispatchEvent(new Event('change'));
    await click('button.import');
  };
  return { page, one, all, type, click, save, choose };
}

describe('ResumePage', () => {
  it('loads the active version into the editor', async () => {
    const { page, one, all } = await render(new FakeApi());

    expect(page.textContent).toContain('Versão 3');
    expect(one('#name').value).toBe('Ada');
    expect(all('.skill input').map((i) => i.value)).toEqual(['Go', 'SQL']);
    expect(one('.experience [data-field="company"]').value).toBe('Acme');
    expect(one('.experience [data-field="endDate"]').value).toBe(''); // current job
    expect(one<HTMLTextAreaElement>('.experience .highlight textarea').value).toBe('Built the API');
  });

  it('starts empty when nothing was saved yet', async () => {
    const api = new FakeApi();
    api.current = fail(404, { code: 'resume_not_found', error: 'no resume saved yet' });
    const { page, one, all } = await render(api);

    expect(page.textContent).toContain('Nenhum currículo salvo ainda');
    expect(one('#name').value).toBe('');
    expect(all('.experience')).toHaveLength(0);
  });

  // A draft or an edit must not vanish when the Owner leaves the page.
  describe('unsaved changes', () => {
    const unsaved = (page: HTMLElement) => page.querySelector('.unsaved') !== null;

    it('has none right after loading', async () => {
      const { page } = await render(new FakeApi());

      expect(unsaved(page)).toBe(false);
    });

    it('has some after an edit, and none after saving it', async () => {
      const { page, one, type, save } = await render(new FakeApi());

      await type(one('#name'), 'Ada Lovelace');
      expect(unsaved(page)).toBe(true);

      await save();
      expect(unsaved(page)).toBe(false);
    });

    it('counts an imported draft, which is not saved yet', async () => {
      const api = new FakeApi();
      api.importAnswer = of({ resume: { ...saved, name: 'Ada Byron' }, problems: [] });
      const { page, choose } = await render(api);

      await choose([new File(['%PDF-'], 'cv.pdf')]);

      expect(unsaved(page)).toBe(true);
    });

    it('asks the browser to confirm closing the tab', async () => {
      const { one, type } = await render(new FakeApi());
      await type(one('#name'), 'Ada Lovelace');

      const event = new Event('beforeunload', { cancelable: true });
      window.dispatchEvent(event);

      expect(event.defaultPrevented).toBe(true);
    });

    it('lets the tab close when nothing changed', async () => {
      await render(new FakeApi());

      const event = new Event('beforeunload', { cancelable: true });
      window.dispatchEvent(event);

      expect(event.defaultPrevented).toBe(false);
    });
  });

  it('saves the edited resume as a new version', async () => {
    const api = new FakeApi();
    const { page, one, type, save } = await render(api);

    await type(one('#name'), 'Ada Lovelace');
    await save();

    expect(api.saved).toEqual([{ ...saved, name: 'Ada Lovelace' }]);
    expect(page.querySelector('[role="status"]')?.textContent).toContain('Versão 4 salva');
  });

  it('adds and removes list items', async () => {
    const api = new FakeApi();
    const { all, type, click, save } = await render(api);

    await click('button.remove-skill', 1); // SQL
    await click('button.add-highlight');
    await type(all('.experience .highlight textarea')[1], 'Led the migration');
    await click('button.add-experience');
    const second = all('.experience')[1];
    await type(second.querySelector('[data-field="company"]')!, 'Beta');
    await type(second.querySelector('[data-field="role"]')!, 'Intern');
    await type(second.querySelector('[data-field="startDate"]')!, '2020-01');
    await type(second.querySelector('[data-field="endDate"]')!, '2021-12');
    await save();

    const body = api.saved[0];
    expect(body.skills).toEqual(['Go']);
    expect(body.experiences[0].highlights).toEqual(['Built the API', 'Led the migration']);
    expect(body.experiences[1]).toEqual({
      company: 'Beta',
      role: 'Intern',
      startDate: '2020-01',
      endDate: '2021-12',
      highlights: [],
    });
  });

  it('adds a project and saves it', async () => {
    const api = new FakeApi();
    const { one, all, type, click, save } = await render(api);

    await click('button.add-project');
    await type(one('.project [data-field="url"]'), 'javascript:alert(1)');
    await save();
    expect(api.saved).toHaveLength(0); // a name is missing and the link is not http(s)

    await type(one('.project [data-field="name"]'), 'Curriculum Sender');
    await type(one('.project [data-field="url"]'), 'https://github.com/ada/cs');
    await type(all('.project .highlight textarea')[0], 'Built with Claude Code');
    await save();

    expect(api.saved[0].projects).toEqual([
      {
        name: 'Curriculum Sender',
        url: 'https://github.com/ada/cs',
        highlights: ['Built with Claude Code'],
      },
    ]);
  });

  it('points to the fields to fix and does not save', async () => {
    const api = new FakeApi();
    const { page, one, type, save } = await render(api);

    await type(one('#name'), '');
    await type(one('.experience [data-field="startDate"]'), '01/2022');
    await save();

    expect(api.saved).toEqual([]);
    expect(page.textContent).toContain('Informe seu nome');
    expect(page.textContent).toContain('AAAA-MM');
    expect(page.querySelector('[role="alert"]')?.textContent).toContain(
      'Corrija os campos marcados',
    );
  });

  it('needs at least one experience or education', async () => {
    const api = new FakeApi();
    const { page, click, save } = await render(api);

    await click('button.remove-experience');
    await save();

    expect(api.saved).toEqual([]);
    expect(page.querySelector('[role="alert"]')?.textContent).toContain(
      'ao menos uma experiência ou formação',
    );
  });

  it('shows what the API rejected', async () => {
    const api = new FakeApi();
    api.saveAnswer = fail(422, {
      error: 'resume is invalid',
      details: ['experience 0: end date is before start date'],
    });
    const { page, save } = await render(api);

    await save();

    const alert = page.querySelector('[role="alert"]')!;
    expect(alert.textContent).toContain('Não consegui salvar');
    expect(alert.textContent).toContain('end date is before start date');
  });

  it('imports files into the editor as a draft that is not saved yet', async () => {
    const api = new FakeApi();
    api.current = fail(404, { code: 'resume_not_found', error: 'x' });
    api.importAnswer = of({
      resume: { ...saved, name: 'Ada (importada)' },
      problems: ['education 0: degree is required'],
    });
    const { page, one, choose } = await render(api);
    const pdf = new File(['%PDF'], 'cv.pdf');
    const docx = new File(['PK'], 'cv.docx');

    await choose([pdf, docx]);

    expect(api.imported).toEqual([[pdf, docx]]);
    expect(one('#name').value).toBe('Ada (importada)');
    const notice = page.querySelector('.import-notice')!;
    expect(notice.textContent).toContain('nada foi salvo');
    expect(notice.textContent).toContain('degree is required');
    expect(api.saved).toEqual([]);
  });

  it('says what the import cost, when it is known', async () => {
    const api = new FakeApi();
    api.importAnswer = of({
      resume: saved,
      problems: [],
      usage: {
        model: 'claude-haiku-5-5',
        inputTokens: 4000,
        outputTokens: 1500,
        costMicroUsd: 1150,
      },
    });
    const { page, choose } = await render(api);

    await choose([new File(['%PDF'], 'cv.pdf')]);

    const notice = page.querySelector('.import-notice')!.textContent!.replace(/\s/g, ' ');
    expect(notice).toContain('Custo estimado: US$ 0,0012');
    expect(notice).toContain('claude-haiku-5-5');
  });

  it('shows no cost line when the import has no usage', async () => {
    const { page, choose } = await render(new FakeApi());

    await choose([new File(['%PDF'], 'cv.pdf')]);

    expect(page.querySelector('.import-notice')!.textContent).not.toContain('Custo');
  });

  it.each<[string, File[], string]>([
    ['no file', [], 'Escolha ao menos um arquivo'],
    [
      'too many files',
      Array.from({ length: 6 }, (_, i) => new File(['%PDF'], `cv${i}.pdf`)),
      'até 5 arquivos',
    ],
    [
      'a file too large',
      [
        Object.defineProperty(new File(['%PDF'], 'big.pdf'), 'size', {
          value: 10 * 1024 * 1024 + 1,
        }),
      ],
      'big.pdf',
    ],
  ])('checks the files before uploading: %s', async (_, files, text) => {
    const api = new FakeApi();
    const { page, choose } = await render(api);

    await choose(files);

    expect(api.imported).toEqual([]);
    expect(page.querySelector('[role="alert"]')?.textContent).toContain(text);
  });

  it.each<[number, string]>([
    [415, 'Só são aceitos arquivos PDF e DOCX'],
    [422, 'Não consegui ler os arquivos'],
    [413, 'limite de envio'],
    [502, 'não conseguiu converter'],
  ])('explains an import error %d', async (status, text) => {
    const api = new FakeApi();
    api.importAnswer = fail(status, {
      error: 'x',
      details: ['cv.txt: only PDF and DOCX files are accepted'],
    });
    const { page, one, choose } = await render(api);

    await choose([new File(['x'], 'cv.txt')]);

    const alert = page.querySelector('[role="alert"]')!;
    expect(alert.textContent).toContain(text);
    expect(alert.textContent).toContain('cv.txt');
    expect(one('#name').value).toBe('Ada'); // the editor keeps what it had
  });

  it('explains why Claude is unavailable during an import', async () => {
    const api = new FakeApi();
    api.importAnswer = fail(503, { code: 'llm_no_credit', error: 'x' });
    const { page, choose } = await render(api);

    await choose([new File(['x'], 'cv.pdf')]);

    expect(page.querySelector('[role="alert"]')?.textContent).toContain('créditos');
  });
});
