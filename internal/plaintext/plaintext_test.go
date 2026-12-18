package plaintext

import "testing"

func TestFromHTML(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"paragraphs", "<p>Здравствуйте!</p><p>Ждём вас&nbsp;в среду.</p>", "Здравствуйте!\nЖдём вас в среду."},
		{"line breaks", "Первая<br>Вторая<br/>Третья", "Первая\nВторая\nТретья"},
		{"hidden parts", "<html><head><title>T</title><style>p{}</style></head><body><script>x()</script><div>Текст</div></body></html>", "Текст"},
		{"inline tags", "<p>Время: <b>15:00</b>, <a href=\"#\">ссылка</a></p>", "Время: 15:00, ссылка"},
		{"empty blocks", "<p>A</p><p></p><div><br></div><p>B</p>", "A\nB"},
		{"text between blocks", "<td>A</td>\n  <td>B</td>", "A\nB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FromHTML(tt.in); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTidy(t *testing.T) {
	in := "  a   b \r\n\r\n\r\n  c\t d  \n"
	if got, want := Tidy(in), "a b\n\nc d"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		in    string
		limit int
		want  string
	}{
		{"Привет", 3, "При"},
		{"Привет", 6, "Привет"},
		{"Привет", 10, "Привет"},
		{"abc", 0, ""},
	}
	for _, tt := range tests {
		if got := Truncate(tt.in, tt.limit); got != tt.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", tt.in, tt.limit, got, tt.want)
		}
	}
}
