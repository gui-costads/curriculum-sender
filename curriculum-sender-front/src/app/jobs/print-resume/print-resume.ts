import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { Title } from '@angular/platform-browser';
import { RouterLink } from '@angular/router';
import { Certification, Language } from '../../api/api.models';
import { ApiService } from '../../api/api.service';
import { httpUrl } from '../../shared/safe-url';

type Lang = 'pt' | 'en';

// The resume itself is already in the job's language; only these labels
// come from the page. The API does not store the job's language, so the
// Owner picks it (Portuguese by default).
const labels = {
  pt: {
    summary: 'Resumo',
    experience: 'Experiência',
    projects: 'Projetos',
    education: 'Formação',
    skills: 'Competências',
    certifications: 'Certificações',
    languages: 'Idiomas',
    current: 'atual',
  },
  en: {
    summary: 'Summary',
    experience: 'Experience',
    projects: 'Projects',
    education: 'Education',
    skills: 'Skills',
    certifications: 'Certifications',
    languages: 'Languages',
    current: 'Present',
  },
} as const;

/** "2024-03" → "03/2024"; anything else is shown as it is. */
function month(value: string): string {
  const m = /^(\d{4})-(\d{2})$/.exec(value);
  return m ? `${m[2]}/${m[1]}` : value;
}

/**
 * A tailored resume laid out as a document, for the browser to print or
 * save as PDF ("Salvar como PDF" in the print dialog). The browser's PDF
 * keeps the text selectable, which applicant tracking systems need, and no
 * PDF library is involved: the print stylesheet hides everything but the
 * document.
 */
@Component({
  selector: 'app-print-resume',
  imports: [RouterLink],
  templateUrl: './print-resume.html',
  styleUrl: './print-resume.css',
})
export class PrintResume {
  private readonly api = inject(ApiService);
  private readonly title = inject(Title);

  /** From the route /vagas/:id/curriculo/:tailoredId. */
  readonly id = input.required<string>();
  readonly tailoredId = input.required<string>();

  protected readonly lang = signal<Lang>('pt');
  protected readonly text = computed(() => labels[this.lang()]);

  protected readonly detail = rxResource({
    params: () => this.id(),
    stream: ({ params: id }) => this.api.getJobPosting(id),
  });

  protected readonly tailored = computed(() =>
    this.detail.hasValue()
      ? this.detail.value().tailoredResumes.find((t) => t.id === this.tailoredId())?.resume
      : undefined,
  );

  protected readonly notFound = computed(
    () => !!this.detail.error() || (this.detail.hasValue() && !this.tailored()),
  );

  constructor() {
    // The browser suggests the page title as the PDF's file name.
    effect(() => {
      const resume = this.tailored();
      if (resume && this.detail.hasValue()) {
        const company = this.detail.value().jobPosting.company;
        this.title.setTitle(['Currículo', resume.name, company].filter(Boolean).join(' - '));
      }
    });
  }

  protected period(start: string, end: string | null): string {
    const from = month(start);
    const to = end === null ? this.text().current : month(end);
    return [from, to].filter(Boolean).join(' – ');
  }

  // Built here, not in the template: a formatter re-wrapping the template
  // would put spaces inside "Name: level".
  protected certification(c: Certification): string {
    return c.name + (c.issuer ? ` — ${c.issuer}` : '') + (c.date ? ` (${month(c.date)})` : '');
  }

  protected language(l: Language): string {
    return l.level ? `${l.name}: ${l.level}` : l.name;
  }

  protected readonly httpUrl = httpUrl;

  protected print(): void {
    window.print();
  }
}
