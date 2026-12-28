import { Component, input, output, signal } from '@angular/core';

/** The recovery codes, on the only occasion they can be read. */
@Component({
  selector: 'app-recovery-codes',
  template: `
    <p class="lede">
      {{ lead() }} Guarde estes códigos num lugar seguro, fora do celular: cada um substitui o
      aplicativo uma vez, e eles não aparecem de novo.
    </p>
    <ul class="codes">
      @for (code of codes(); track code) {
        <li>{{ code }}</li>
      }
    </ul>
    <div class="row">
      <button type="button" class="btn" (click)="copy()">Copiar</button>
      <button type="button" class="kept btn btn-primary" (click)="kept.emit()">
        Já guardei os códigos
      </button>
    </div>
    <p role="status" class="hint">
      @switch (copied()) {
        @case ('yes') {
          Códigos copiados. Cole-os onde vai guardá-los.
        }
        @case ('no') {
          O navegador não deixou copiar. Selecione os códigos e copie à mão.
        }
      }
    </p>
  `,
  styles: `
    .codes {
      columns: 2;
      max-width: 26rem;
      margin: var(--space-4) 0;
      padding: 0;
      list-style: none;
      font-family: var(--font-mono);
    }
  `,
})
export class RecoveryCodes {
  readonly codes = input.required<string[]>();
  readonly lead = input('O segundo fator está ativo.');
  readonly kept = output<void>();
  protected readonly copied = signal<'yes' | 'no' | null>(null);

  protected async copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(this.codes().join('\n'));
      this.copied.set('yes');
    } catch {
      this.copied.set('no');
    }
  }
}
