import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { firstValueFrom } from 'rxjs';
import { ApiService } from './api.service';
import { JobPostingDetail, JobPostingList, ResumeVersion } from './api.models';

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
