import { TestBed } from '@angular/core/testing';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { NEVER } from 'rxjs';
import { ApiService } from './api/api.service';
import { routes } from './app.routes';
import { unsavedChangesGuard } from './shared/unsaved-changes';
import { JobDetail } from './jobs/job-detail/job-detail';
import { JobList } from './jobs/job-list/job-list';
import { NewJob } from './jobs/new-job/new-job';
import { ResumePage } from './resume/resume-page/resume-page';
import { PrintResume } from './jobs/print-resume/print-resume';

describe('routes', () => {
  let getJobPosting: (id: string) => unknown;
  const requested: string[] = [];

  beforeEach(() => {
    getJobPosting = (id: string) => {
      requested.push(id);
      return NEVER;
    };
    TestBed.configureTestingModule({
      providers: [
        provideRouter(routes, withComponentInputBinding()),
        {
          provide: ApiService,
          useValue: {
            listJobPostings: () => NEVER,
            getJobPosting: (id: string) => getJobPosting(id),
            getResume: () => NEVER,
          },
        },
      ],
    });
  });

  it('opens the job history at the root', async () => {
    const harness = await RouterTestingHarness.create();
    const page = await harness.navigateByUrl('/', JobList);
    expect(page).toBeInstanceOf(JobList);
  });

  it('opens a job posting by its id', async () => {
    const harness = await RouterTestingHarness.create();
    await harness.navigateByUrl('/vagas/a1', JobDetail);
    expect(requested).toContain('a1');
  });

  it('opens the new job form at /vagas/nova (not a job posting with id "nova")', async () => {
    const harness = await RouterTestingHarness.create();
    expect(await harness.navigateByUrl('/vagas/nova', NewJob)).toBeInstanceOf(NewJob);
    expect(requested).not.toContain('nova');
  });

  it('opens the base resume at /curriculo', async () => {
    const harness = await RouterTestingHarness.create();
    expect(await harness.navigateByUrl('/curriculo', ResumePage)).toBeInstanceOf(ResumePage);
  });

  it('opens only the links of invitation and recovery without a session', () => {
    expect(routes.filter((r) => r.data?.['open']).map((r) => r.path)).toEqual([
      'convite',
      'recuperar',
    ]);
  });

  it('guards the base resume against leaving unsaved changes', () => {
    const route = routes.find((r) => r.path === 'curriculo');
    expect(route?.canDeactivate).toContain(unsavedChangesGuard);
  });

  it('opens the printable resume at /vagas/:id/curriculo/:tailoredId', async () => {
    const harness = await RouterTestingHarness.create();
    const page = await harness.navigateByUrl('/vagas/a1/curriculo/t1', PrintResume);
    expect(page).toBeInstanceOf(PrintResume);
  });

  it('sends unknown paths to the job history', async () => {
    const harness = await RouterTestingHarness.create();
    expect(await harness.navigateByUrl('/nao-existe', JobList)).toBeInstanceOf(JobList);
  });
});
