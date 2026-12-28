// Command accounts manages who can use this installation. It is a command on
// the server and not a screen or a route (ADR 0003): no account of the site
// has power over the others.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	spending "github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/password"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/postgres"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/secretbox"
)

const usage = `Uso:
  accounts invite [--existing-data] EMAIL   cria um convite de uso único, válido por 48 horas
  accounts disable EMAIL                    desativa a conta, sem apagar nada
  accounts enable EMAIL                     reativa a conta
  accounts recover [--reset-second-factor] EMAIL
                                            cria um link de uso único, válido por 1 hora, para trocar a senha
  accounts limit EMAIL DOLARES              muda quanto a pessoa pode gastar com o Claude por mês (padrão: 1); 0 bloqueia
  accounts new-key                          cria a chave do segundo fator (SECOND_FACTOR_KEY)

  --existing-data         entrega à pessoa os dados salvos antes de existirem contas
  --reset-second-factor   também remove o segundo fator, para quem perdeu o aplicativo e os códigos`

var errUsage = errors.New("comando inválido")

// service is what the command needs from application.AccountService.
type service interface {
	Invite(ctx context.Context, email string, existingData bool) (application.Invited, error)
	Disable(ctx context.Context, email string) error
	Enable(ctx context.Context, email string) error
	SetMonthlyLimit(ctx context.Context, email, dollars string) error
	Recover(ctx context.Context, email string, resetSecondFactor bool) (application.Recovering, error)
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Erro:", explain(err))
		if errors.Is(err, errUsage) {
			fmt.Fprintln(os.Stderr, usage)
		}
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 1 && args[0] == "new-key" {
		fmt.Fprintf(out, "Acrescente esta linha ao .env e guarde uma cópia fora da máquina. Sem ela, todos precisam configurar o segundo fator de novo:\n\nSECOND_FACTOR_KEY=%s\n", secretbox.NewKey())
		return nil
	}
	site, err := publicURL(os.Getenv("PUBLIC_URL"))
	if err != nil {
		return err
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL não está definida (veja o .env.example)")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	db, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return errors.New("DATABASE_URL inválida") // the pgx error could show parts of it
	}
	defer db.Close()
	svc := application.NewAccountService(postgres.NewAccountRepository(db), password.Argon2id{}, time.Now)
	return execute(ctx, args, svc, site, out)
}

func execute(ctx context.Context, args []string, svc service, site string, out io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	flags := flag.NewFlagSet("accounts", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	existing, reset := false, false
	switch args[0] {
	case "invite":
		flags.BoolVar(&existing, "existing-data", false, "")
	case "recover":
		flags.BoolVar(&reset, "reset-second-factor", false, "")
	}
	want := 1
	if args[0] == "limit" {
		want = 2
	}
	// Options after the e-mail would be left in Args, so the count is
	// exact: a misplaced --existing-data is an error, never ignored.
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != want {
		return errUsage
	}
	email := flags.Arg(0)

	switch args[0] {
	case "invite":
		inv, err := svc.Invite(ctx, email, existing)
		if err != nil {
			return err
		}
		// The token goes after the #: browsers never send that part, so it
		// stays out of server logs and Referer headers.
		fmt.Fprintf(out, "Convite criado, válido até %s. Envie o link só para a pessoa; ele não aparece de novo:\n\n%s/convite#%s\n",
			inv.ExpiresAt.Local().Format("02/01/2006 15:04"), site, inv.Token)
		if inv.UnclaimedData {
			fmt.Fprintln(out, "\nAtenção: há dados salvos sem conta, e este convite NÃO dá acesso a eles. Se forem desta pessoa, crie outro com --existing-data; ele substitui este.")
		}
	case "recover":
		link, err := svc.Recover(ctx, email, reset)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Link criado, válido até %s. Confirme por voz ou pessoalmente quem está pedindo e envie só para a pessoa; ele não aparece de novo:\n\n%s/recuperar#%s\n",
			link.ExpiresAt.Local().Format("02/01/2006 15:04"), site, link.Token)
		if reset {
			fmt.Fprintln(out, "\nAtenção: este link também remove o segundo fator. Quem o abrir entra na conta só com ele.")
		}
	case "limit":
		if err := svc.SetMonthlyLimit(ctx, email, flags.Arg(1)); err != nil {
			return err
		}
		fmt.Fprintf(out, "Limite mudado: até US$ %s por mês. Vale já para a próxima chamada.\n", flags.Arg(1))
	case "disable":
		if err := svc.Disable(ctx, email); err != nil {
			return err
		}
		fmt.Fprintln(out, "Conta desativada. Os dados continuam salvos.")
	case "enable":
		if err := svc.Enable(ctx, email); err != nil {
			return err
		}
		fmt.Fprintln(out, "Conta ativada.")
	default:
		return errUsage
	}
	return nil
}

// publicURL is the address people open, from PUBLIC_URL. Outside this
// machine it must be HTTPS: the link carries a secret.
func publicURL(s string) (string, error) {
	if s == "" {
		return "http://localhost:8080", nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", errors.New("PUBLIC_URL precisa ser só o endereço do site, como https://cv.exemplo.com")
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return "", errors.New("PUBLIC_URL precisa usar https fora desta máquina")
	}
	return u.Scheme + "://" + u.Host, nil
}

// explain translates the errors whoever runs the command can fix.
func explain(err error) string {
	var pgErr *pgconn.PgError
	var connErr *pgconn.ConnectError
	switch {
	case errors.Is(err, account.ErrEmailInvalid):
		return "o e-mail não é válido."
	case errors.Is(err, account.ErrEmailTaken):
		return "este e-mail já tem uma conta. Se ela estiver desativada, use enable."
	case errors.Is(err, account.ErrNotFound):
		return "não existe conta com este e-mail."
	case errors.Is(err, spending.ErrLimitInvalid):
		return "o limite precisa ser um valor em dólares de 0 a 1000, como 5 ou 2.50."
	case errors.Is(err, account.ErrDisabled):
		return "a conta está desativada. Reative com enable antes de recuperar."
	case errors.Is(err, account.ErrNoExistingData):
		return "não há dados sem conta para entregar. Convide sem --existing-data."
	case errors.Is(err, postgres.ErrSeveralOwners):
		return "há dados de mais de uma pessoa sem conta, e não dá para saber quais entregar."
	case errors.As(err, &connErr):
		return "não consegui conectar ao PostgreSQL. Confira se ele está rodando e a DATABASE_URL."
	case errors.As(err, &pgErr) && pgErr.Code == "42P01": // undefined_table
		return "o banco ainda não tem as tabelas de contas. Inicie a API uma vez e tente de novo."
	default:
		return err.Error()
	}
}
