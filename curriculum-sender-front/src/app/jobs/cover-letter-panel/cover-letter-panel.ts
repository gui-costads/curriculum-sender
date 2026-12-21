import { Component, input, output, signal } from '@angular/core';
import { CoverLetter } from '../../api/api.models';
import { describeUsage } from '../../shared/usage';

/** The letter as plain text: paragraphs separated by a blank line. */
export function letterText(letter: CoverLetter): string {
  return letter.paragraphs.map((p) => p.text).join('\n\n');
}

type CopyState = 'idle' | 'copied' | 'failed';

/**
 * The cover letter of one tailored resume. Presentational: the page writes
 * the letter (API) and passes it in; this shows it, copies it and asks for a
 * new one through `write`.
 */
@Component({
  selector: 'app-cover-letter-panel',
  templateUrl: './cover-letter-panel.html',
  styleUrl: './cover-letter-panel.css',
})
export class CoverLetterPanel {
  readonly letter = input<CoverLetter>();
  /** True while Claude writes: the button stays locked (one request at a time). */
  readonly writing = input(false);
  readonly write = output<void>();

  protected readonly describeUsage = describeUsage;
  protected readonly copy = signal<CopyState>('idle');

  // A second letter costs again: ask first, as for anything that spends.
  protected askToWrite() {
    if (
      this.letter() &&
      !window.confirm('Escrever outra carta? Ela substitui esta na tela e tem um novo custo.')
    ) {
      return;
    }
    this.copy.set('idle');
    this.write.emit();
  }

  // The Clipboard API only works on a secure context (localhost counts) and
  // may be refused by the browser: then the Owner selects the text by hand.
  protected async copyText(letter: CoverLetter) {
    try {
      await navigator.clipboard.writeText(letterText(letter));
      this.copy.set('copied');
    } catch {
      this.copy.set('failed');
    }
  }
}
