-- İçerik sayfalarındaki örnek/yanlış bilgileri düzeltir ve satış sözleşmesi sayfalarını ekler.
-- Yalnızca bilinen hazır metinler değiştirilir; yönetim panelinden yazılmış içerik korunur.
-- {{...}} alanlarını site, yönetim panelindeki ayarlardan doldurur (frontend/lib/page-tokens.ts).

SET NAMES utf8mb4;

UPDATE pages SET content = REPLACE(content, '<br>Örnek Mah. Deneme Sk. No: 1<br>Kadıköy / İstanbul</p>', '<br>{{adres}}</p>') WHERE slug = 'iletisim';

UPDATE pages SET content =
  REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(content,
    '<a href="tel:08501234567">0850 123 45 67</a>', '<a href="tel:{{telefon_link}}">{{telefon}}</a>'),
    '<a href="tel:05322000955">0532 200 09 55</a>', '<a href="tel:{{telefon_link}}">{{telefon}}</a>'),
    '<a href="tel:0532000955">0532 200 09 55</a>', '<a href="tel:{{telefon_link}}">{{telefon}}</a>'),
    '<strong>WhatsApp:</strong> 0850 123 45 67', '<strong>WhatsApp:</strong> {{whatsapp}}'),
    '<strong>WhatsApp:</strong> 0532 200 09 55', '<strong>WhatsApp:</strong> {{whatsapp}}'),
    '  <li><strong>Canlı Destek:</strong> Sağ alttaki destek balonundan anlık sohbet başlatabilirsiniz.</li>\n', '')
WHERE slug IN ('iletisim', 'musteri-hizmetleri');

UPDATE pages SET content =
  REPLACE(REPLACE(REPLACE(content,
    'Yurtiçi Kargo ve MNG Kargo ile', 'Aras Kargo ile'),
    '39,90 TL (500 TL üzeri alışverişte ücretsiz)', '{{standart_kargo}} ({{ucretsiz_kargo}} ve üzeri alışverişte ücretsiz)'),
    '59,90 TL (aynı gün kargoya verilir)', '{{hizli_kargo}} (aynı gün kargoya verilir)')
WHERE slug = 'kargo-teslimat';

UPDATE pages SET content =
  REPLACE(REPLACE(REPLACE(content,
    '500 TL üzeri alışveriş gerçekten kargo bedava mı?', '{{ucretsiz_kargo}} ve üzeri alışverişte kargo gerçekten ücretsiz mi?'),
    'Evet, 500 TL üzeri tüm siparişlerde standart kargo tamamen ücretsizdir.', 'Evet, ürün toplamı {{ucretsiz_kargo}} ve üzeri olan siparişlerde standart kargo ücretsizdir.'),
    'Evet, üye olmadan sipariş verebilirsiniz. Ancak siparişlerinizi takip etmek ve hızlı yeniden alışveriş için üyelik önerilir.', 'Ürünleri üye olmadan sepetinize ekleyebilirsiniz; siparişi tamamlamak için üye girişi yapmanız gerekir.')
WHERE slug = 'sss';

UPDATE pages SET content = REPLACE(REPLACE(content, '5.0200+ orijinal ürün', '20.000''den fazla orijinal ürün'), '5.000+ orijinal ürün', '20.000''den fazla orijinal ürün') WHERE slug = 'hakkimizda';

INSERT IGNORE INTO pages (slug, title, content, is_active, meta_title, meta_description, created_at, updated_at) VALUES
('on-bilgilendirme-formu', 'Ön Bilgilendirme Formu',
'<p class="lead">Bu form, 6502 sayılı Tüketicinin Korunması Hakkında Kanun ve Mesafeli Sözleşmeler Yönetmeliği uyarınca, siparişinizi onaylamadan önce sizi bilgilendirmek için hazırlanmıştır.</p>
<h2>1. Satıcı</h2>
<ul>
  <li><strong>Unvan:</strong> {{unvan}}</li>
  <li><strong>Site:</strong> istanbulvitamin.com (İstanbul Vitamin)</li>
  <li><strong>Adres:</strong> {{adres}}</li>
  <li><strong>Telefon:</strong> {{telefon}}</li>
  <li><strong>E-posta:</strong> {{eposta}}</li>
  <li><strong>Vergi dairesi:</strong> {{vergi_dairesi}}</li>
  <li><strong>Vergi numarası:</strong> {{vergi_no}}</li>
  <li><strong>MERSİS numarası:</strong> {{mersis}}</li>
  <li><strong>KEP adresi:</strong> {{kep}}</li>
</ul>
<h2>2. Ürün ve Fiyat</h2>
<p>Ürünlerin temel nitelikleri ürün sayfalarında; seçtiğiniz ürünler, adetleri, vergiler dahil fiyatları, indirimler, kargo ücreti ve ödeyeceğiniz toplam tutar ödeme sayfasındaki sipariş özetinde gösterilir. Ürün fiyatlarına KDV dahildir.</p>
<h2>3. Kargo ve Teslimat</h2>
<ul>
  <li>Standart kargo ücreti {{standart_kargo}}''dir; ürün toplamı {{ucretsiz_kargo}} ve üzeri olan siparişlerde ücretsizdir.</li>
  <li>Hızlı kargo ücreti {{hizli_kargo}}''dir.</li>
  <li>Siparişler Aras Kargo ile, belirttiğiniz teslimat adresine gönderilir.</li>
  <li>Teslimat, siparişin satıcıya ulaşmasından itibaren en geç 30 gün içinde yapılır.</li>
</ul>
<h2>4. Ödeme</h2>
<p>Ödeme, ödeme sayfasında sunulan yöntemlerden biriyle yapılır. Kart ödemeleri PayTR altyapısında 3D Secure ile işlenir; kart bilgileriniz sitemizde saklanmaz. Havale/EFT siparişleri ödemenin hesaba ulaşmasıyla hazırlanır.</p>
<h2>5. Cayma Hakkı</h2>
<p>Ürünü teslim aldığınız tarihten itibaren 14 gün içinde, gerekçe göstermeden ve cezai şart ödemeden cayma hakkınız vardır. Cayma bildiriminizi <a href="/hesabim/siparisler">Siparişlerim</a> sayfasından ya da aşağıdaki iletişim bilgilerinden iletebilirsiniz.</p>
<ul>
  <li>E-posta: {{eposta}}</li>
  <li>Telefon: {{telefon}}</li>
</ul>
<p>Cayma bildiriminin ulaşmasından itibaren 14 gün içinde ödemeniz, ödeme yönteminize uygun şekilde iade edilir. Anlaşmalı kargo firmamız Aras Kargo ile yapılan iade gönderimleri ücretsizdir.</p>
<h2>6. Cayma Hakkının Kullanılamayacağı Ürünler</h2>
<p>Teslimden sonra ambalajı, bandı veya mührü açılmış olup sağlık ve hijyen açısından iadesi uygun olmayan ürünlerde ve çabuk bozulabilen ya da son kullanma tarihi geçebilecek ürünlerde cayma hakkı kullanılamaz.</p>
<h2>7. Şikâyet ve İtiraz</h2>
<p>Şikâyet ve itirazlarınızı, kanunda belirtilen parasal sınırlar dahilinde yerleşim yerinizdeki veya ürünü satın aldığınız yerdeki Tüketici Hakem Heyeti''ne ya da Tüketici Mahkemesi''ne iletebilirsiniz.</p>',
1, 'Ön Bilgilendirme Formu | İstanbul Vitamin', 'Sipariş öncesi satıcı, fiyat, kargo, ödeme ve cayma hakkı bilgileri.', NOW(), NOW()),

('mesafeli-satis-sozlesmesi', 'Mesafeli Satış Sözleşmesi',
'<p class="lead">Bu sözleşme, istanbulvitamin.com üzerinden verilen siparişlerde alıcı ile satıcı arasındaki hak ve yükümlülükleri düzenler. Alıcı, siparişi onaylayarak sözleşmeyi ve Ön Bilgilendirme Formu''nu kabul etmiş olur.</p>
<h2>1. Taraflar</h2>
<p><strong>Satıcı</strong></p>
<ul>
  <li><strong>Unvan:</strong> {{unvan}}</li>
  <li><strong>Site:</strong> istanbulvitamin.com (İstanbul Vitamin)</li>
  <li><strong>Adres:</strong> {{adres}}</li>
  <li><strong>Telefon:</strong> {{telefon}}</li>
  <li><strong>E-posta:</strong> {{eposta}}</li>
  <li><strong>Vergi dairesi:</strong> {{vergi_dairesi}}</li>
  <li><strong>Vergi numarası:</strong> {{vergi_no}}</li>
  <li><strong>MERSİS numarası:</strong> {{mersis}}</li>
</ul>
<p><strong>Alıcı:</strong> Siparişte adı, adresi ve iletişim bilgileri yer alan kişidir.</p>
<h2>2. Sözleşmenin Konusu</h2>
<p>Sözleşmenin konusu, alıcının elektronik ortamda sipariş verdiği ürünlerin satışı ve teslimidir. Ürünlerin adı, adedi, vergiler dahil satış fiyatı, indirimler, kargo ücreti ve toplam bedel sipariş özetinde ve sipariş kaydında yer alır; bu bilgiler sözleşmenin ayrılmaz parçasıdır.</p>
<h2>3. Ödeme</h2>
<p>Alıcı, toplam bedeli siparişte seçtiği ödeme yöntemiyle öder. Ödemenin satıcıya ulaşmaması ya da banka tarafından iptal edilmesi halinde satıcının teslim yükümlülüğü doğmaz.</p>
<h2>4. Teslimat</h2>
<ul>
  <li>Ürünler Aras Kargo ile alıcının siparişte belirttiği adrese gönderilir.</li>
  <li>Teslimat en geç 30 gün içinde yapılır.</li>
  <li>Ürünün teslimine kadar oluşan kayıp ve hasardan satıcı sorumludur.</li>
  <li>Ürünün temin edilemeyeceği anlaşılırsa alıcı bilgilendirilir ve ödenen tutar 14 gün içinde iade edilir.</li>
</ul>
<h2>5. Cayma Hakkı</h2>
<p>Alıcı, ürünü teslim aldığı tarihten itibaren 14 gün içinde gerekçe göstermeden ve cezai şart ödemeden sözleşmeden cayabilir. Bildirim <a href="/hesabim/siparisler">Siparişlerim</a> sayfasından veya satıcının iletişim bilgileri üzerinden yapılır. Alıcı, bildirimi yaptıktan sonra ürünü 14 gün içinde geri gönderir.</p>
<p>Satıcı, cayma bildiriminin ulaşmasından itibaren 14 gün içinde, teslimat masrafları dahil tahsil ettiği tutarı alıcının ödeme yöntemine uygun şekilde iade eder. Anlaşmalı kargo firması Aras Kargo ile yapılan iade gönderimleri ücretsizdir.</p>
<h2>6. Cayma Hakkının İstisnaları</h2>
<ul>
  <li>Teslimden sonra ambalajı, bandı veya mührü açılmış olup iadesi sağlık ve hijyen açısından uygun olmayan ürünler</li>
  <li>Çabuk bozulabilen veya son kullanma tarihi geçebilecek ürünler</li>
</ul>
<h2>7. Ayıplı Ürün</h2>
<p>Ürünün ayıplı olması halinde alıcı, 6502 sayılı Kanun''da düzenlenen seçimlik haklarını kullanabilir.</p>
<h2>8. Uyuşmazlıkların Çözümü</h2>
<p>Uyuşmazlıklarda, kanunda belirtilen parasal sınırlar dahilinde alıcının yerleşim yerindeki veya işlemin yapıldığı yerdeki Tüketici Hakem Heyetleri ile Tüketici Mahkemeleri yetkilidir.</p>',
1, 'Mesafeli Satış Sözleşmesi | İstanbul Vitamin', 'İstanbul Vitamin siparişleri için mesafeli satış sözleşmesi.', NOW(), NOW());
