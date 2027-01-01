package decisoes

import "testing"

func TestParecidos(t *testing.T) {
	for _, x := range []struct {
		a, b  string
		quero bool
	}{
		{"Mando desculpa para quem recebeu atrasado?", "Mando mensagem de desculpa pelo pedido atrasado?", true},
		{"Publico o post de Natal hoje?", "Posso publicar o post de Natal?", false}, // só "post" e "natal" iguais: pouco para juntar
		{"Publico o vídeo do episódio 14?", "Publico o vídeo do episódio 15?", true},
		{"Apago as cópias de 2024?", "Aprova a página nova?", false},
		{"Pode ligar?", "Pode ligar?", false},
	} {
		if parecidos(palavras(x.a), palavras(x.b)) != x.quero {
			t.Errorf("%q e %q: queria %v", x.a, x.b, x.quero)
		}
	}
}

func TestNormalizar(t *testing.T) {
	if a, b := normalizar(" Cor da CAPA — Verão! "), normalizar("cor-da-capa verao"); a != b || a != "cor da capa verao" {
		t.Fatalf("%q %q", a, b)
	}
}
