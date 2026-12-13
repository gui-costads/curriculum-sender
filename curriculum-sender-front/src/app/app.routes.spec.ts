import { TestBed } from '@angular/core/testing';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { NEVER } from 'rxjs';
import { ApiService } from './api/api.service';
import { routes } from './app.routes';
import { JobDetail } from './jobs/job-detail/job-detail';
import { JobList } from './jobs/job-list/job-list';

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

  it('sends unknown paths to the job history', async () => {
    const harness = await RouterTestingHarness.create();
    expect(await harness.navigateByUrl('/nao-existe', JobList)).toBeInstanceOf(JobList);
  });
});
