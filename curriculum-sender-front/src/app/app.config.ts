import { ApplicationConfig, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideHttpClient, withFetch, withInterceptors } from '@angular/common/http';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import { routes } from './app.routes';
import { sessionInterceptor } from './session/session-interceptor';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    // withComponentInputBinding: route params (:id) arrive as component inputs.
    provideRouter(routes, withComponentInputBinding()),
    // withFetch: HttpClient uses the browser's fetch API.
    // The interceptor deals with a session that ended, for every request.
    provideHttpClient(withFetch(), withInterceptors([sessionInterceptor])),
  ],
};
