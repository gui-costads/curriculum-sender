import { Routes } from '@angular/router';

// loadComponent: each page is a separate file the browser downloads only
// when the route is first opened (lazy loading).
export const routes: Routes = [
  { path: '', pathMatch: 'full', redirectTo: 'vagas' },
  {
    path: 'vagas',
    title: 'Vagas',
    loadComponent: () => import('./jobs/job-list/job-list').then((m) => m.JobList),
  },
  {
    path: 'vagas/:id',
    title: 'Vaga',
    loadComponent: () => import('./jobs/job-detail/job-detail').then((m) => m.JobDetail),
  },
  { path: '**', redirectTo: 'vagas' },
];
