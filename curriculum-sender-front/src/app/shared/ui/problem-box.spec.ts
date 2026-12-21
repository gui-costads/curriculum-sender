import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ProblemBox } from './problem-box';

@Component({
  imports: [ProblemBox],
  template: `<app-problem-box [message]="message" [details]="details" />`,
})
class Host {
  message = 'Não consegui salvar.';
  details: string[] = [];
}

async function render(details: string[]) {
  const fixture = TestBed.createComponent(Host);
  fixture.componentInstance.details = details;
  await fixture.whenStable();
  return fixture.nativeElement as HTMLElement;
}

describe('ProblemBox', () => {
  it('announces the message as an alert and lists the details', async () => {
    const page = await render(['name is required', 'experiences[0]: date']);

    const alert = page.querySelector('[role="alert"]')!;
    expect(alert.textContent).toContain('Não consegui salvar.');
    const items = [...alert.querySelectorAll('li')].map((li) => li.textContent?.trim());
    expect(items).toEqual(['name is required', 'experiences[0]: date']);
  });

  it('shows no list when there are no details', async () => {
    const page = await render([]);

    expect(page.querySelector('[role="alert"] ul')).toBeNull();
  });
});
