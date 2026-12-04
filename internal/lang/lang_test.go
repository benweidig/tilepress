package lang

import (
	"strings"
	"testing"
)

func TestPrimary(t *testing.T) {
	tests := []struct {
		tag  string
		want string
		ok   bool
	}{
		{"en", "en", true},
		{"en-US", "en", true},
		{" de_DE ", "de", true},
		{"ger", "de", true},
		{"FRE", "fr", true},
		{"nl", "nl", true},
		{"nld", "", false},
		{"English", "", false},
		{"", "", false},
		{"enfr", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.tag, func(t *testing.T) {
			// ACT
			got, ok := Primary(tt.tag)

			// ASSERT
			if got != tt.want || ok != tt.ok {
				t.Errorf("Primary(%q) = %q, %v; want %q, %v", tt.tag, got, ok, tt.want, tt.ok)
			}
		})
	}
}

// samples hold a few sentences of everyday prose per language.
var samples = map[string]string{
	"de": `Es war einmal ein Mann, der in einem kleinen Haus am Rande des Waldes wohnte. Er hatte nicht viel,
aber er war mit seinem Leben zufrieden. Jeden Morgen ging er in den Wald und sammelte Holz für den Winter.
Die Kinder aus dem Dorf kamen oft zu ihm, und er erzählte ihnen Geschichten von früher. Sie hörten ihm gern zu,
denn er wusste viel über die Tiere und die Pflanzen, die im Wald lebten. Auch die alten Leute mochten ihn.`,
	"en": `It was a cold morning when she left the house and walked down to the harbour. The boats were still
in the water, and the men were loading the nets for the day. She had not been there for many years, but
everything looked as it had when she was a child. He was waiting for her at the end of the pier, with his
hands in the pockets of a coat that was too big for him. They did not speak for a long time.`,
	"es": `Era una mañana fría cuando salió de la casa y caminó hasta el puerto. Los barcos estaban todavía en
el agua, y los hombres cargaban las redes para el día. No había estado allí desde hacía muchos años, pero
todo parecía igual que cuando era niña. Él la esperaba al final del muelle, con las manos en los bolsillos
de un abrigo que era demasiado grande para él. No hablaron durante mucho tiempo, y luego se fueron al pueblo.`,
	"fr": `C'était un matin froid quand elle quitta la maison et descendit jusqu'au port. Les bateaux étaient
encore dans l'eau, et les hommes chargeaient les filets pour la journée. Elle n'était pas venue depuis des
années, mais tout ressemblait à ce qu'elle avait connu enfant. Il l'attendait au bout de la jetée, les mains
dans les poches d'un manteau qui était trop grand pour lui. Ils ne parlèrent pas pendant un long moment.`,
	"it": `Era una mattina fredda quando lasciò la casa e scese fino al porto. Le barche erano ancora in acqua,
e gli uomini caricavano le reti per la giornata. Non era più tornata da molti anni, ma tutto sembrava come
quando era bambina. Lui la aspettava alla fine del molo, con le mani nelle tasche di un cappotto che era
troppo grande per lui. Non parlarono per molto tempo, e poi si incamminarono verso il paese che non vedevano.`,
	"pl": `Był zimny poranek, kiedy wyszła z domu i zeszła do portu. Łodzie były jeszcze na wodzie, a mężczyźni
ładowali sieci na cały dzień. Nie była tu od wielu lat, ale wszystko wyglądało tak, jak wtedy, gdy była
dzieckiem. Czekał na nią na końcu mola, z rękami w kieszeniach płaszcza, który był na niego za duży.
Długo nic nie mówili, a potem poszli do miasta. To był dzień, którego nie zapomniała już nigdy, i wie o tym.`,
	"pt": `Era uma manhã fria quando ela saiu de casa e desceu até ao porto. Os barcos ainda estavam na água, e
os homens carregavam as redes para o dia. Não estava ali há muitos anos, mas tudo parecia como quando era
criança. Ele esperava por ela no fim do cais, com as mãos nos bolsos de um casaco que era grande demais para
ele. Não falaram durante muito tempo, e depois foram para a vila, onde a mãe dela os esperava com o jantar.`,
	"ru": `Было холодное утро, когда она вышла из дома и спустилась к порту. Лодки ещё стояли на воде, и мужчины
грузили сети на весь день. Она не была здесь много лет, но всё выглядело так же, как в детстве. Он ждал её в
конце причала, засунув руки в карманы пальто, которое было ему велико. Они долго не говорили, и это было
хорошо. Потом он сказал, что всё будет так же, как прежде, и она ему поверила, но не сразу.`,
	"sv": `Det var en kall morgon när hon lämnade huset och gick ner till hamnen. Båtarna låg fortfarande i
vattnet, och männen lastade näten för dagen. Hon hade inte varit där på många år, men allt såg ut som när hon
var barn. Han väntade på henne vid slutet av piren, med händerna i fickorna på en rock som var för stor för
honom. De talade inte på länge, och sedan gick de till byn där hennes mor väntade med maten.`,
	"uk": `Був холодний ранок, коли вона вийшла з дому і спустилася до порту. Човни ще стояли на воді, а чоловіки
вантажили сіті на цілий день. Вона не була тут багато років, але все виглядало так само, як у дитинстві. Він
чекав на неї в кінці причалу, і руки його були в кишенях пальта, що було йому завелике. Вони довго не
говорили, і це було добре. Потім він сказав, що все буде так, як раніше, та вона ще не вірила йому.`,
}

func TestDetect(t *testing.T) {
	for _, want := range Hyphenated {
		t.Run(want, func(t *testing.T) {
			// ACT
			got, ok := Detect(samples[want])

			// ASSERT
			if !ok || got != want {
				t.Errorf("Detect = %q, %v", got, ok)
			}
		})
	}
}

func TestDetectNeedsEnoughText(t *testing.T) {
	// ACT
	_, ok := Detect("The cat sat on the mat.")

	// ASSERT
	if ok {
		t.Error("detected a language from one sentence")
	}
}

func TestDetectRejectsAMix(t *testing.T) {
	// ACT
	_, ok := Detect(samples["en"] + strings.Repeat(" ", 1) + samples["de"])

	// ASSERT
	if ok {
		t.Error("detected one language in a mix of two")
	}
}
