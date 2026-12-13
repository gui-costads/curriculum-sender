import { Component } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';

// The shell: a header and the place (<router-outlet>) where the router shows
// the page that matches the URL. Standalone component: it lists in `imports`
// exactly what its template uses — no NgModule.
@Component({
  selector: 'app-root',
  imports: [RouterOutlet, RouterLink, RouterLinkActive],
  templateUrl: './app.html',
  styleUrl: './app.css',
})
export class App {}
