import { Component, computed, input } from '@angular/core';
import { httpUrl } from '../safe-url';

/**
 * A link that came from data (a job URL, a resume link). Only http(s)
 * becomes clickable, in a new tab that cannot reach back to this page
 * (noopener) nor learn where it came from (noreferrer); anything else
 * (javascript:, data:...) is shown as text.
 */
@Component({
  selector: 'app-external-link',
  template: `
    @if (href(); as link) {
      <a class="external" [href]="link" target="_blank" rel="noopener noreferrer">{{ url() }}</a>
    } @else {
      <span class="external-text">{{ url() }}</span>
    }
  `,
  styles: `
    :host {
      overflow-wrap: anywhere;
    }
  `,
})
export class ExternalLink {
  readonly url = input.required<string>();
  protected readonly href = computed(() => httpUrl(this.url()));
}
