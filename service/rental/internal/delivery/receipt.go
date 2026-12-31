package delivery

import (
	"bytes"
	"html/template"
	"strconv"

	"github.com/gin-gonic/gin"

	"service-rental/internal/domain"
)

// rupiah mengubah 1500000 menjadi Rp1.500.000.
func rupiah(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return "Rp" + s
}

// Tampilan struk. html/template otomatis mengamankan isi teks.
var receiptPage = template.Must(template.New("struk").Funcs(template.FuncMap{"rupiah": rupiah, "short": domain.Short}).Parse(`<!DOCTYPE html>
<html lang="id">
<head>
<meta charset="utf-8">
<title>Struk RCP-{{short .Invoice.ID}}</title>
<style>
body{background:#eee;margin:0;padding:24px;font:13px/1.5 "Courier New",monospace;color:#000}
.struk{width:300px;margin:auto;background:#fff;padding:20px 16px}
.tengah{text-align:center}
.baris{display:flex;justify-content:space-between;gap:8px}
.baris span:last-child{text-align:right;overflow-wrap:anywhere}
hr{border:0;border-top:1px dashed #000;margin:8px 0}
.total{font-size:16px;font-weight:bold}
button{display:block;margin:16px auto;padding:8px 24px}
@page{margin:0}
@media print{body{background:#fff;padding:0}button{display:none}}
</style>
</head>
<body>
<div class="struk">
<div class="tengah"><b>VENDOR SEWA ALAT MEDIS</b><br>Struk Pembayaran</div>
<hr>
<div class="baris"><span>No</span><span>RCP-{{short .Invoice.ID}}</span></div>
<div class="baris"><span>Tgl</span><span>{{.Transaction.TransactionDate.Local.Format "02/01/2006 15:04"}}</span></div>
<div class="baris"><span>Order</span><span>{{.Transaction.OrderID}}</span></div>
<div class="baris"><span>RS</span><span>ID {{short .Contract.HospitalID}}</span></div>
<div class="baris"><span>Kontrak</span><span>#{{short .Contract.ID}}</span></div>
<hr>
<div>{{.Transaction.Name}}</div>
{{range .Contract.Items}}<div class="baris"><span>Alat {{short .EquipmentID}}</span><span>x{{.Quantity}}</span></div>
{{end}}<div class="baris"><span>Total sewa</span><span>{{rupiah .Contract.Price}}</span></div>
<div class="baris"><span>Cicilan {{.Invoice.Sequence}}/{{.Contract.Months}}</span><span>{{rupiah .Invoice.Amount}}</span></div>
<hr>
<div class="baris total"><span>TOTAL</span><span>{{rupiah .Transaction.Amount}}</span></div>
<div class="baris"><span>Jatuh tempo</span><span>{{.Invoice.DueDate.Format "02/01/2006"}}</span></div>
<hr>
<div class="tengah total">*** LUNAS ***</div>
<hr>
<div class="tengah">Terima kasih<br>Simpan struk ini sebagai<br>bukti pembayaran</div>
</div>
<button onclick="window.print()">Cetak</button>
</body>
</html>
`))

// Struk pembayaran berupa halaman yang bisa dicetak.
func (h handler) receipt(c *gin.Context) {
	n, ok := id(c)
	if !ok {
		return
	}
	data, err := h.s.Receipt(user(c), n)
	var page bytes.Buffer
	if err == nil {
		err = receiptPage.Execute(&page, data)
	}
	if err != nil {
		reply(c, 0, nil, err)
		return
	}
	c.Data(200, "text/html; charset=utf-8", page.Bytes())
}
