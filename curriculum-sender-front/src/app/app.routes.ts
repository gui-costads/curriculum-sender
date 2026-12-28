import { Routes } from '@angular/router';
import { unsavedChangesGuard } from './shared/unsaved-changes';

// loadComponent: each page is a separate file the browser downloads only
// when the route is first opened (lazy loading).
export const routes: Routes = [
  { path: '', pathMatch: 'full', redirectTo: 'vagas' },
  {
    path: 'vagas',
    title: 'Vagas',
    loadComponent: () => import('./jobs/job-list/job-list').then((m) => m.JobList),
  },
  // Before vagas/:id: the router takes the first match, so "nova" would
  // otherwise be read as a job posting id.
  {
    path: 'vagas/nova',
    title: 'Nova vaga',
    loadComponent: () => import('./jobs/new-job/new-job').then((m) => m.NewJob),
  },
  {
    path: 'vagas/:id',
    title: 'Vaga',
    loadComponent: () => import('./jobs/job-detail/job-detail').then((m) => m.JobDetail),
  },
  {
    path: 'vagas/:id/curriculo/:tailoredId',
    title: 'Currículo para impressão',
    loadComponent: () => import('./jobs/print-resume/print-resume').then((m) => m.PrintResume),
  },
  {
    path: 'curriculo',
    title: 'Currículo base',
    canDeactivate: [unsavedChangesGuard], // an imported draft or an edit must not vanish
    loadComponent: () => import('./resume/resume-page/resume-page').then((m) => m.ResumePage),
  },
  {
    path: 'conta',
    title: 'Minha conta',
    loadComponent: () => import('./account/account-page').then((m) => m.AccountPage),
  },
  {
    path: 'convite',
    title: 'Aceitar convite',
    // This one and the next are the only pages that need no session (see App).
    data: { open: true, link: 'invitation' },
    loadComponent: () => import('./session/new-password/new-password').then((m) => m.NewPassword),
  },
  {
    path: 'recuperar',
    title: 'Trocar a senha',
    data: { open: true, link: 'recovery' },
    loadComponent: () => import('./session/new-password/new-password').then((m) => m.NewPassword),
  },
  { path: '**', redirectTo: 'vagas' },
];
