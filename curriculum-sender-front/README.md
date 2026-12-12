# curriculum-sender-front

Frontend em Angular 22 do curriculum-sender. Decisões, convenções e regras de
segurança estão no `CLAUDE.md` da raiz do repositório.

```powershell
npm ci                      # instala exatamente o package-lock.json, sem scripts
npx ng serve                # http://localhost:4200 (a API precisa estar em :8080)
npx ng test --watch=false
npx ng build
```
