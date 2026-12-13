import { ApplicationConfig, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideHttpClient, withFetch } from '@angular/common/http';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import { routes } from './app.routes';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    // withComponentInputBinding: route params (:id) arrive as component inputs.
    provideRouter(routes, withComponentInputBinding()),
    // withFetch: HttpClient uses the browser's fetch API.
    provideHttpClient(withFetch()),
  ],
};
