// gmailclient/client.go
package gmailclient

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

const tokenFile = "token.json"

// NewService crea y retorna un nuevo servicio de Gmail autenticado.
func NewService(credentialsFile string) (*gmail.Service, error) {
	ctx := context.Background()

	b, err := os.ReadFile(credentialsFile)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el archivo de credenciales '%s': %w", credentialsFile, err)
	}

	config, err := google.ConfigFromJSON(b, gmail.GmailReadonlyScope)
	if err != nil {
		return nil, fmt.Errorf("no se pudo parsear el archivo de secretos del cliente: %w", err)
	}

	client := getClient(config)
	srv, err := gmail.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("no se pudo crear el cliente de Gmail: %w", err)
	}

	log.Println("✅ Servicio de Gmail autenticado correctamente.")
	return srv, nil
}

// getClient se encarga de la autenticación OAuth 2.0
// getClient obtains a client, refreshing and saving the token if necessary.
func getClient(config *oauth2.Config) *http.Client {
	tok, err := tokenFromFile(tokenFile)
	if err != nil {
		log.Println("No se encontró un token local, obteniendo uno nuevo desde la web...")
		tok = getTokenFromWeb(config)
		saveToken(tokenFile, tok)
	}

	// Create a new TokenSource. This will handle automatic token refreshing.
	tokenSource := config.TokenSource(context.Background(), tok)

	// We wrap the original TokenSource with our own to save the token on refresh.
	savingTokenSource := &savingTokenSource{
		source:    tokenSource,
		tokenPath: tokenFile,
	}

	return oauth2.NewClient(context.Background(), savingTokenSource)
}

func getTokenFromWeb(config *oauth2.Config) *oauth2.Token {
	authURL := config.AuthCodeURL("state-token", oauth2.AccessTypeOffline)
	fmt.Printf("Ve a la siguiente URL en tu navegador y autoriza la aplicación: \n%v\n", authURL)
	fmt.Printf("Luego, ingresa el código de autorización que recibas: ")

	var authCode string
	if _, err := fmt.Scan(&authCode); err != nil {
		log.Fatalf("No se pudo leer el código de autorización: %v", err)
	}

	tok, err := config.Exchange(context.TODO(), authCode)
	if err != nil {
		log.Fatalf("No se pudo obtener el token desde la web: %v", err)
	}
	return tok
}

func tokenFromFile(file string) (*oauth2.Token, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tok := &oauth2.Token{}
	err = json.NewDecoder(f).Decode(tok)
	return tok, err
}

func saveToken(path string, token *oauth2.Token) {
	fmt.Printf("Guardando el token de credenciales en: %s\n", path)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		log.Fatalf("No se pudo guardar el token: %v", err)
	}
	defer f.Close()
	json.NewEncoder(f).Encode(token)
}

// savingTokenSource is a wrapper for oauth2.TokenSource that saves the token
// whenever it's refreshed.
type savingTokenSource struct {
	source    oauth2.TokenSource
	tokenPath string
	mu        sync.Mutex // guards the token saving
}

// Token returns a token. It's part of the oauth2.TokenSource interface.
func (s *savingTokenSource) Token() (*oauth2.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Get the token from the underlying source.
	t, err := s.source.Token()
	if err != nil {
		return nil, err
	}

	// If the token has been refreshed, save it.
	// A simple way to check is if the new token is different from the one we would get from file.
	// Note: A more robust check might be needed if multiple processes access the file.
	// For this CLI tool, this approach is generally safe.
	existingToken, _ := tokenFromFile(s.tokenPath)
	if existingToken == nil || t.AccessToken != existingToken.AccessToken {
		saveToken(s.tokenPath, t)
	}

	return t, nil
}
