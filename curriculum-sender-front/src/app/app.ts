import { Component } from '@angular/core';
import { RouterOutlet } from '@angular/router';

// The shell: a header and the place (<router-outlet>) where the router shows
// the page that matches the URL. Standalone component: it lists in `imports`
// exactly what its template uses — no NgModule.
@Component({
  selector: 'app-root',
  imports: [RouterOutlet],
  templateUrl: './app.html',
  styleUrl: './app.css',
})
export class App {}
