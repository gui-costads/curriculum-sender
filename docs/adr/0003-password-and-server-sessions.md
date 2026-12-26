# Senha própria e sessão guardada no servidor

O **Owner** entra com e-mail e senha (guardada só como hash Argon2id), e a sessão é um código
aleatório num cookie `HttpOnly`, `Secure` e `SameSite`, do qual o banco guarda apenas o hash.
Escolhido porque uma instalação self-hosted não deve depender de outra empresa para o login, e
porque sair, trocar a senha ou desativar a conta precisa cortar o acesso na hora.

O segundo fator (TOTP, com códigos de recuperação) é obrigatório para todos. O segredo dele fica
cifrado no banco com uma chave que só existe no ambiente: perdê-la obriga todos a configurar de
novo. A recuperação de acesso é um link gerado por quem administra o servidor, porque o sistema não
envia e-mail.

O login vale em toda instalação, inclusive local: uma opção "sem login" ligada por engano num
servidor público exporia tudo.

## Considered Options

- **Login com Google:** recusado. Cada pessoa que instala teria de criar e manter um cadastro no Google Cloud.
- **Passkey:** recusada por enquanto. Resiste melhor a phishing, mas exige biblioteca nova e as chaves deixam de funcionar se o domínio mudar.
- **JWT:** recusado. O servidor não consegue cancelar um token antes de vencer sem guardar estado, que é o que ele evitaria.
- **Tela de administração:** recusada. Contas são criadas e desativadas por um comando no servidor, para nenhuma conta do site ter poder sobre as outras.
