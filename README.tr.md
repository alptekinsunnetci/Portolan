<p align="center">
  <img src="docs/images/icon.png" width="128" height="128" alt="Portolan simgesi">
</p>

<h1 align="center">Portolan</h1>

<p align="center"><strong>SFTP · FTP · FTPS · SSH · RDP</strong></p>

<p align="center">
  <a href="https://github.com/alptekinsunnetci/Portolan/releases/latest"><img alt="Son sürüm" src="https://img.shields.io/github/v/release/alptekinsunnetci/Portolan?label=release&color=1f5c9e"></a>
  <a href="https://github.com/alptekinsunnetci/Portolan/actions/workflows/build.yml"><img alt="Derleme" src="https://github.com/alptekinsunnetci/Portolan/actions/workflows/build.yml/badge.svg?branch=main"></a>
  <img alt="macOS 13 ve üstü" src="https://img.shields.io/badge/macOS-13%2B-0a1836?logo=apple&logoColor=white">
  <img alt="Apple silicon ve Intel" src="https://img.shields.io/badge/Apple%20silicon%20%2B%20Intel-universal-2c77c4">
  <a href="LICENSE"><img alt="Lisans" src="https://img.shields.io/badge/license-Apache%202.0%20%2B%20Commons%20Clause-555555"></a>
</p>

<p align="center">
  <a href="README.md">English</a> · <strong>Türkçe</strong> · <a href="README.de.md">Deutsch</a> · <a href="README.ru.md">Русский</a> · <a href="README.az.md">Azərbaycanca</a>
</p>

macOS için yerel (native) **SFTP, FTP ve FTPS** istemcisi; **SSH terminali** ve **Uzak Masaüstü (RDP)** de içerir. Birden fazla sunucuyu aynı anda açık tutar; her birinin kendi aktarım kuyruğu vardır. Uzak metin dosyaları için yerleşik bir düzenleyici, otomatik klasör eşitleme ve kayıtlı bağlantıları düzenli tutmak için klasörler de içerir.

Adını, Orta Çağ denizcilerinin limandan limana yol bulmak için kullandığı portolan haritalarından alır; simgedeki rüzgârgülü de bu haritalardan gelir. Programın eski adı macSFTPClient idi; bkz. [macSFTPClient'tan geçiş](#macsftpclienttan-geçiş).

![Ana pencere](docs/images/main-tr.png)

Sürüm **1.3** · macOS 13 Ventura ve üstü · Apple silicon ve Intel (universal uygulama) · Go ağ çekirdekli SwiftUI uygulaması; başka bir çalışma zamanı kurmak gerekmez

Windows sürümü: [netio.winSftpClient](https://github.com/alptekinsunnetci/winSftpClient).

## Özellikler

- **Protokoller**

  | Protokol | Varsayılan port | Not |
  | --- | --- | --- |
  | SFTP | 22 | SSH üzerinden. Parola ya da OpenSSH özel anahtarı (parolalı veya parolasız). |
  | FTP | 21 | Şifrelenmez: parola ve dosyalar ağda açık gider. |
  | FTPS, açık TLS (AUTH TLS) | 21 | Bağlantı düz başlar, sonra TLS'e geçer. |
  | FTPS, örtük TLS | 990 | Bağlantı baştan TLS'tir. |
  | SSH (terminal) | 22 | Yalnızca terminal; dosya aktarımı yok. Parola ya da OpenSSH özel anahtarı. |
  | Uzak Masaüstü (RDP) | 3389 | Oturum penceresinde bir Windows masaüstü. TLS ve ağ düzeyinde kimlik doğrulama (NLA); pano metni iki yönlü. |

- **Çoklu oturum.** Her bağlantı kenar çubuğunda bir oturum olarak açılır. Her oturumun kendi aktarım kuyruğu, eşitleme kuralları ve günlüğü vardır. Aynı sunucu birden fazla kez açılabilir.
- **İki panelli dosya yöneticisi.** Solda bu Mac, sağda sunucu bulunur. Yeniden adlandırma, silme, klasör oluşturma, yol kopyalama ve yerel öğeyi Finder'da gösterme yapılabilir. SFTP'de ayrıca `chmod` yapılabilir. Silinen yerel öğeler Çöp Sepeti'ne taşınır.
- **Sürükle bırak.** Finder'dan ya da sol panelden sunucu paneline bırakılan dosyalar yüklenir. Sunucudaki dosyalar sol panele sürüklenince indirilir.
- **Aktarım kuyruğu.** Dosya ve klasörler yüklenir ya da indirilir. İlerleme, hız ve kalan süre gösterilir; işler iptal edilebilir ya da tekrar denenebilir. Bir dosyanın üzerine yazılmadan önce üzerine yazma, atlama ya da yalnızca boyutu farklı olanları gönderme seçilebilir; bu, yarıda kalan bir klasör aktarımını sürdürmek için kullanışlıdır. Dosyaların değiştirilme tarihi korunur.
- **Uzak dosya düzenleyici.** Sunucudaki her metin dosyası düzenlenip kaydedilebilir: `.php`, `.asp`, `.aspx`, `.py`, `.go`, `.txt`, `.json`, `.xml`, `.conf` ve diğerleri. Kodlama ve satır sonları korunur. Ayrıntılar: [Uzak dosya düzenleyici](#uzak-dosya-düzenleyici).
- **Otomatik klasör eşitleme.** Bu Mac'teki bir klasörde yapılan değişiklikler sunucudaki bir klasöre gönderilir. Ayrıntılar: [Otomatik klasör eşitleme](#otomatik-klasör-eşitleme).
- **SSH terminali.** Yerleşik terminal: yalnızca terminal olan bir SSH bağlantısı açın ya da bir SFTP bağlantısında **Terminal** düğmesiyle, aynı oturumu kullanarak terminal açın. Ayrıntılar: [SSH terminali](#ssh-terminali).
- **Uzak Masaüstü.** Windows bilgisayarlara ve sunuculara RDP ile bağlanın. Masaüstü pencereye sığar, ⌘ tuşu Ctrl gibi çalışır, bir tarafta kopyalanan metin öbür tarafta yapıştırılabilir. Ayrıntılar: [Uzak Masaüstü](#uzak-masaüstü).
- **Kayıtlı bağlantılar için klasörler.** Kayıtlı bağlantıları müşteriye ya da projeye göre klasörlere ve alt klasörlere ayırın, sürükleyerek taşıyın. Ayrıntılar: [Klasörler](#klasörler).
- **Uygulama içinden güncelleme.** Portolan menüsündeki *Güncellemeleri denetle…* yenilikleri gösterir ve yeni sürümü denetledikten sonra kurar; Portolan günde bir kez kendisi de bakar. Ayrıntılar: [Güncelleme](#güncelleme).
- **Otomatik yeniden bağlanma.** Bağlantı koparsa önce 2 sn sonra tekrar denenir; bekleme her seferinde ikiye katlanır ve en çok 1 dk olur. Yanlış parola ya da reddedilen anahtar durumunda yeniden denenmez.
- **Sunucu doğrulaması.** SSH sunucu anahtarları ve güvenilmeyen FTPS sertifikaları ilk bağlantıda onaylatılır. Sonradan değişirlerse uyarı gösterilir ve varsayılan seçim reddetmektir.
- **Parolalar Anahtar Zinciri'nde.** Kaydedilen parolalar ve anahtar parolaları macOS Anahtar Zinciri'nde tutulur, programın dosyalarına hiç yazılmaz. İsteğe bağlı ana parola, bağlantı listesinin tamamını şifreler. Ayrıntılar: [Güvenlik](#güvenlik).
- **Beş dil.** Türkçe, English, Deutsch, Русский ve Azərbaycanca. Program macOS dilinizi izler; *Ayarlar > Genel > Dil* yalnızca bu programın dilini değiştirir.

## Ekran görüntüleri

| Uzak dosya düzenleyici (Türkçe metinli UTF-8 dosya) | Otomatik klasör eşitleme |
| --- | --- |
| ![Düzenleyici](docs/images/editor.png) | ![Eşitleme](docs/images/sync.png) |
| **Bağlantı ayarları** | **Ana parola sorusu** |
| ![Bağlantı](docs/images/connection.png) | ![Kilit](docs/images/unlock.png) |
| **Yazılım güncellemesi** | **Portolan hakkında** |
| ![Yazılım güncellemesi](docs/images/update.png) | ![Portolan hakkında](docs/images/about.png) |

**SSH terminali**: terminaliyle birlikte bir SSH bağlantısı

![SSH terminali](docs/images/terminal.png)

Ana pencere diğer dillerde: [English](docs/images/main-en.png) · [Deutsch](docs/images/main-de.png) · [Русский](docs/images/main-ru.png) · [Azərbaycanca](docs/images/main-az.png)

## Kurulum

### Homebrew ile

```bash
brew install --cask alptekinsunnetci/tap/portolan
```

Homebrew indirilen dosyayı SHA-256 özetiyle doğrular; cask da karantina işaretini kaldırır. Bu yüzden uygulama, aşağıda anlatılan Gatekeeper uyarısı olmadan açılır. Sonrası için:

```bash
brew upgrade --cask portolan                 # güncelle
brew uninstall --cask portolan               # kaldır, ayarlar kalsın
brew uninstall --zap --cask portolan         # bağlantıları ve ayarları da sil
```

Uygulama kaldırıldıktan sonra kayıtlı parolalar Anahtar Zinciri'nde kalır; önce *Ayarlar > Güvenlik > Kayıtlı parolaları Anahtar Zinciri'nden sil…* ile silin.

### Disk görüntüsünden (dmg)

1. [Releases](https://github.com/alptekinsunnetci/Portolan/releases/latest) sayfasından `Portolan-<sürüm>.dmg` dosyasını indirin, açın ve **Portolan**'ı **Uygulamalar** (Applications) klasörüne sürükleyin.
2. Uygulama Apple Developer ID ile imzalanmamış ve noter onayından (notarization) geçmemiştir. Bu yüzden macOS, indirilen kopyanın ilk açılışında uygulamayı doğrulayamadığını söyleyip açmaz. Uyarıyı, uygulamayı Çöp Sepeti'ne taşımadan kapatın, sonra:
   - **Sistem Ayarları > Gizlilik ve Güvenlik**'i açın, aşağıdaki Portolan mesajına inip **Yine de Aç**'a tıklayın ve parolanızla onaylayın; ya da
   - yalnızca macOS 13 ve 14'te: Finder'da uygulamaya Control tuşuyla tıklayın, **Aç**'ı ve ardından yine **Aç**'ı seçin; ya da
   - Terminal'de: `xattr -dr com.apple.quarantine /Applications/Portolan.app`

   Bu yalnızca bir kez gerekir. Kendi [derlediğiniz](#derleme) kopya bu adım olmadan açılır.

### Güncelleme

Portolan 1.3'ten itibaren kendini günceller. **Portolan > Güncellemeleri denetle…** (ya da *Ayarlar > Genel*'deki düğme) GitHub'daki son sürümü sorar ve sürüm notlarını gösterir. **Güncelle** düğmesi sonra:

1. disk görüntüsünü indirir; sürümle birlikte yayımlanan SHA-256 özetiyle (`SHA256SUMS.txt`) ve GitHub'ın dosya yüklenirken hesapladığı özetle karşılaştırır;
2. uygulamayı görüntüden çıkarır; paket kimliğini, sürümünü ve kod imzasını denetler;
3. çıkmadan önceki olağan soruları sorar (süren aktarımlar, kaydedilmemiş dosyalar), yeni uygulamayı eskisinin yerine koyar ve yeniden açar.

Hesabınız Portolan'ın bulunduğu klasöre yazamıyorsa macOS bir yöneticinin parolasını sorar. Portolan açıkken günde bir kez kendisi de denetler ve yeni sürüm varsa pencereyi gösterir; *Ayarlar > Genel > Güncellemeleri kendiliğinden denetle* bunu kapatır. Denetim sırasında GitHub'a IP adresiniz ve Portolan'ın sürümü dışında bir şey gitmez. Homebrew ile kurduysanız `brew upgrade --cask portolan` eskisi gibi çalışır.

### macSFTPClient'tan geçiş

Portolan, macSFTPClient'ın yeni adıdır. İlk açılışta eski programdan kalanları devralır: bağlantılar ve ayarlar (`~/Library/Application Support/macSFTPClient` klasörü `…/Portolan` olarak taşınır), program tercihleri ve Anahtar Zinciri'ndeki kayıtlı parolalar. Her parola ilk gerektiğinde taşınır; macOS bir kez Portolan'ın onu kullanıp kullanamayacağını sorabilir. Şifreli bağlantı listesi aynı ana parolayla açılır. Sonra eski macSFTPClient.app'i silin: taşımadan sonra boş bir listeyle açılırdı.

Homebrew kullanıyorsanız eski cask'ı, ayarlar kalsın diye `--zap` olmadan kaldırın, sonra yenisini kurun:

```bash
brew uninstall --cask macsftpclient
brew install --cask alptekinsunnetci/tap/portolan
```

## Başlarken

1. **Yeni bağlantı…** (⌘N) düğmesine tıklayın. Protokolü seçip sunucu, kullanıcı ve parolayı (ya da anahtarı) girin.
2. Kenar çubuğundaki kayıtlı bağlantıya çift tıklayarak (ya da ⌘O ile) oturumu açın.
3. İki taraftan birinde dosyaları seçip **Yükle** ya da **İndir**'e tıklayın, karşı tarafa sürükleyin veya çift tıklayın. Sunucudaki bir metin dosyasına çift tıklamak onu düzenleyicide açar.

| Tuş | İşlem |
| --- | --- |
| Çift tıklama / ⌘↓ | Klasörü açar ya da seçileni karşı tarafa aktarır |
| ⌘⌫ | Siler (yerel öğeler Çöp Sepeti'ne gider) |
| ⌘R | Yeniler |
| ⇧⌘. | Bu Mac'teki gizli dosyaları gösterir |
| ⌘N | Yeni bağlantı |
| ⇧⌘N | Kayıtlı bağlantılar için yeni klasör |
| ⌘O | Seçili kayıtlı bağlantıyı açar |
| ⇧⌘W | Oturumu kapatır |
| ⌘T | Seçili oturumda yeni terminal açar |
| ⌘, | Ayarlar |

## Uzak dosya düzenleyici

Sunucu panelindeki bir metin dosyasına çift tıklayın ya da sağ tıklayıp **Düzenle**'yi seçin. Dosya kendi penceresinde açılır; aynı anda birden fazla dosya düzenlenebilir.

- **Kodlama algılanır ve korunur.** Desteklenenler: UTF-8 (BOM'lu veya BOM'suz), UTF-16 LE/BE, Windows-1254 ve ISO-8859-9 (Türkçe), Windows-1252, ISO-8859-1, ISO-8859-15 ve Mac OS Roman (Batı Avrupa), Windows-1251, KOI8-R ve CP866 (Kiril), Windows-1250 ve Windows-1257. Geçerli UTF-8 olmayan dosyalar program dilinin eski kod sayfasıyla okunur (Türkçe ve Azerbaycanca için Windows-1254, Rusça için Windows-1251, diğerleri için Windows-1252). Dosya aynı kodlamayla kaydedilir; böylece `ç ğ ı İ ö ş ü` ve diğer tüm karakterler olduğu gibi kalır.
- **Satır sonları korunur.** LF, CRLF ve eski Mac CR desteklenir. Karışık satır sonları bildirilir.
- **Kodlama ve satır sonu menüleri.** Başka bir kodlama seçildiğinde dosya ya o kodlamayla yeniden açılır (yanlış tahmin edildiyse) ya da kaydederken o kodlamaya dönüştürülür; örneğin Windows-1254'ten UTF-8'e. Satır sonu menüsü LF, CRLF ve CR arasında dönüştürür.
- **Güvenlik önlemleri.**
  - Seçilen kodlamada olmayan bir karakter varsa (ör. Windows-1254'te `ə`) kaydetme durur; satır ve sütun gösterilir ve UTF-8 olarak kaydetme önerilir.
  - Dosya, siz açtıktan sonra sunucuda değiştiyse üzerine yazmadan önce sorulur.
  - Bir dosya bayt bayt aynı şekilde çözülüp yeniden kodlanamıyorsa düzenleyici uyarır.
  - İkili (binary) dosyalar ve 10 MB'tan büyük dosyalar açılmaz.
  - Kaydedilmemiş değişiklikler varken pencereyi kapatmak ya da programdan çıkmak önce sorar.
- **Yerinde kaydetme.** Dosya yerinde yazılır; böylece sunucudaki izinleri ve sahibi değişmez. Kaydetme başarısız olursa metniniz pencerede kalır ve tekrar deneyebilirsiniz.
- **Düz metin.** Akıllı tırnaklar, akıllı tireler, metin değiştirme ve yazım düzeltme kapalıdır; kod yazdığınız gibi kaydedilir.
- **Kısayollar.** ⌘S kaydet · ⌘F bul · ⌥⌘F bul ve değiştir · ⌘G sonrakini bul · ⌘Z geri al.

## Otomatik klasör eşitleme

Bir oturumda alttaki **Eşitleme** sekmesini açıp **Kural ekle…**'ye tıklayın.

- **Bilgisayardaki klasör**: izlenecek klasör.
- **Sunucudaki klasör**: değişikliklerin gideceği yer. Yoksa oluşturulur.
- **Tam yansı** (isteğe bağlı): yerelde silinen ya da yeniden adlandırılan öğeler sunucuda da silinir ya da yeniden adlandırılır.
- **Hariç tutulanlar**: `;` ile ayrılmış ad kalıpları, örneğin `*.tmp; .git; node_modules`. Bir klasör eşleşirse içindeki her şey atlanır. `.DS_Store` ve yaygın geçici dosyalar varsayılan olarak atlanır.
- **Kendiliğinden başlat**: bağlantı açıldığında kural başlar.

Bir kural başladığında önce iki klasörü karşılaştırır ve sunucuda eksik ya da farklı olanları gönderir. Sonra yerel klasörü yaklaşık saniyede bir tarayarak izler; çok büyük klasörler daha seyrek, en geç 30 saniyede bir taranır. Bir değişiklik fark edildikten yaklaşık bir saniye sonra gönderilir. Sürekli değişen bir dosya en az 10 saniyede bir gönderilir.

- Eşitleme **tek yönlüdür**: bu Mac'ten sunucuya.
- Tam yansı açık değilse sunucudan hiçbir şey silinmez.
- Bağlantı koparsa değişiklikler biriktirilir. Yeniden bağlanınca klasörler tekrar karşılaştırılır; böylece hiçbir şey kaçmaz. **Şimdi eşitle** karşılaştırmayı istendiği anda yapar.
- Yerel klasör boş görünüp uzak klasör boş değilse hiçbir şey silinmez. Bu, örneğin harici bir disk çıkarıldığında sunucuyu korur. Tam yansı `/` ya da giriş klasörüne yapılamaz.

## SSH terminali

- **İki yolla açılır.** *SSH — terminal (komut satırı)* türündeki bir bağlantı, bağlanır bağlanmaz dosya panelleri yerine bir terminal gösterir. Bir SFTP bağlantısında araç çubuğundaki **Terminal** düğmesi (ya da *Dosya > Yeni terminal*, ⌘T) aynı SSH bağlantısı üzerinden, yeniden oturum açmadan bir terminal penceresi açar. Bir SSH bağlantısında sekmeler hâlinde birden fazla terminal olabilir.
- **Terminal**, xterm uyumlu [SwiftTerm](https://github.com/migueldeicaza/SwiftTerm) bileşenidir: renkler, UTF-8 metin, fareyle seçim, 10.000 satırlık geçmiş ve `nano`, `vim`, `htop` gibi tam ekran programlar. Pencerenin boyutu değiştikçe sunucuya bildirilir. Option tuşu Türkçe ve Almanca klavyelerde `@`, `[`, `|`, `{` ve `}` gibi karakterleri yazar; Meta olarak kullanılmaz.
- **Kabuk sona erdiğinde** terminal nedenini yazar: `exit`, çıkış kodu ya da kopan bağlantı. Return (ya da **Kabuğu yeniden başlat**) yeni bir kabuk açar. Bağlantı koptuğunda, SSH bağlantısının terminali oturum yeniden bağlanınca yeni bir kabuk açar; SFTP bağlantısının terminal penceresi **Yeniden bağlan** düğmesini gösterir.
- **Kapatma.** Terminal penceresini ya da sekmesini kapatmak kabuğu sonlandırır. Oturum kapatılınca, sorulduktan sonra terminalleri de kapanır.

## Uzak Masaüstü

1. **Yeni bağlantı…** düğmesine tıklayın, **RDP — Windows Uzak Masaüstü**'nü seçin; bilgisayarın adını ya da adresini, kullanıcıyı ve parolayı girin. Etki alanı hesabı için kullanıcıyı `ETKİALANI\kullanıcı` biçiminde yazın.
2. İsteğe bağlı ayarlar:
   - **Ekran çözünürlüğü**: *Pencere boyutu* (bağlanırken pencerenin boyutu; varsayılan) ya da 1920 × 1080 gibi sabit bir boyut.
   - **Klavye düzeni (Windows)**: varsayılan olarak Mac'te o an seçili klavye düzeniyle aynıdır. Tuşlar konumlarıyla gönderilir, karakterleri Windows üretir; bu yüzden Windows'taki düzen, yazarken kullandığınız düzenle aynı olmalıdır.
   - **Hızlı grafik**: yavaş bağlantılar için 16 bit renk ve klasik bitmap'ler. Kapalıyken görüntü, RDP 8 grafik hattı (RemoteFX) üzerinden tam renkli gelir.
3. İlk bağlantıda bilgisayarın sertifikası, FTPS'teki gibi onaya sunulur; Windows bilgisayarlarda genellikle kendinden imzalı bir sertifika bulunur.

![Uzak Masaüstü bağlantı ayarları](docs/images/connection-rdp.png)

Oturumda:

- Masaüstü pencereye sığacak şekilde ölçeklenir. Pencerenin boyutunu değiştirdikten sonra **Pencereye sığdır** yeni boyutla yeniden bağlanır; Windows oturumunuz ve açık programlarınız korunur.
- ⌘ tuşu Ctrl gibi çalışır: ⌘C, ⌘V, ⌘X, ⌘A, ⌘Z, ⌘S ve diğerleri Windows'taki Ctrl kısayollarını yapar. ⌘ tuşuna tek başına basmak Başlat menüsünü açar. ⌘Q, ⌘H ve ⌘, Mac'te kalır. Masaüstünün üstündeki çubukta **Başlat menüsü** ve **Ctrl+Alt+Del** düğmeleri bulunur.
- Mac'te kopyalanan metin Windows'ta yapıştırılabilir; tersi de geçerlidir.
- Bağlantı koparsa diğer protokollerdeki gibi yeniden bağlanılır. Oturumu Windows sonlandırdıysa (oturum kapatıldı, başka bir kullanıcı oturum açtı, boşta kalma süresi doldu) nedeni gösterilir ve yeniden bağlanılmaz.

## Klasörler

Kayıtlı bağlantılar klasörlere, klasörler de alt klasörlere ayrılabilir: müşteriye, projeye ya da ortama göre.

- Yeni klasör: ⇧⌘N, kenar çubuğunda *Kayıtlı bağlantılar* başlığının yanındaki klasör düğmesi ya da bağlantı ayarlarındaki *Yeni klasör…*.
- Bağlantıları ve klasörleri bir klasörün üzerine sürükleyerek o klasöre, *Kayıtlı bağlantılar* başlığının üzerine bırakarak en üst düzeye taşıyın. Sağ tıklayıp **Klasöre taşı**'yı da seçebilirsiniz; bu, birden fazla seçili bağlantıda da çalışır.
- Bir klasöre sağ tıklayarak onu yeniden adlandırabilir, silebilir ya da içinde alt klasör veya yeni bağlantı oluşturabilirsiniz. Klasör silmek hiçbir bağlantıyı silmez: içindekiler bir üst düzeye taşınır.
- Arama alanı her klasördeki bağlantıları bulur. Kapatılan klasörler sonraki açılışta da kapalı kalır.
- Ana parola varsa klasör adları da listenin geri kalanıyla birlikte şifrelenir.

## Güvenlik

Ayarlar `~/Library/Application Support/Portolan` klasöründe durur (*Ayarlar > Genel*).

| Ne | Nasıl korunur |
| --- | --- |
| Klasör | Yalnızca sizin macOS hesabınız açabilir (`0700` izni; dosyalar `0600`). |
| Kaydedilen parolalar ve anahtar parolaları | **macOS Anahtar Zinciri**'nde tutulur (servis adı `net.sunnetci.Portolan`), programın dosyalarına hiç yazılmaz. Yalnızca kutuyu işaretlerseniz kaydedilir; aksi halde her seferinde sorulur ve hiçbir yere yazılmaz. |
| Sunucu, kullanıcı ve klasör bilgilerini içeren bağlantı listesi (`sessions.json`) | Varsayılan olarak okunabilir JSON'dur. **Ana parola** belirlenirse (*Ayarlar > Güvenlik*) dosyanın tamamı, paroladan **Argon2id** ile türetilen anahtarla **AES-256-GCM** kullanılarak şifrelenir. Program her açılışta parolayı sorar. |
| Güvenilen SSH anahtarları ve FTPS sertifikaları (`known_hosts`, `known_certs`) | Sunucu adları, OpenSSH'ın `HashKnownHosts` ayarındaki gibi **özetlenerek (hash)** saklanır. |

*Ayarlar > Güvenlik > Kayıtlı parolaları Anahtar Zinciri'nden sil* kayıtlı tüm parolaları tek adımda siler.

Kalan riskler: Kendi hesabınızda çalışan kötü amaçlı bir yazılım sizin okuyabildiklerinizi okuyabilir ya da tuş vuruşlarınızı kaydedebilir. Düz FTP parolayı şifresiz gönderir; mümkünse SFTP ya da FTPS kullanın. Unutulan ana parola kurtarılamaz; program şifreli dosyayı kenara alıp boş bir listeyle başlayabilir.

## Derleme

macOS 13 ve üstü, Xcode 16 ve üstü (ya da Command Line Tools: `xcode-select --install`) ve Go 1.26 ya da daha yenisi gerekir. İlk derleme SwiftTerm paketini Swift Package Manager ile indirir.

```sh
bash scripts/build.sh              # build/Portolan.app ve build/Portolan-<sürüm>.dmg
bash scripts/build.sh --universal  # Apple silicon + Intel
bash scripts/run-dev.sh            # debug derleme; günlüğü görmek için Terminal'den başlatılır
```

Betik Go çekirdeğini statik kütüphane (`libmsccore.a`) olarak derler, çevirileri üretir, `app/` klasöründeki Swift paketini derler, uygulama paketini oluşturup ad-hoc imzalar ve disk görüntüsünü hazırlar. Seçenekleri `bash scripts/build.sh --help` listeler. GitHub Actions her push'ta universal disk görüntüsünü derler (`.github/workflows/build.yml`).

Go testleri süreç içinde gerçek SSH/SFTP ve FTP/FTPS sunucuları başlatır ve her platformda çalışır:

```sh
go test ./...
```

Uzak Masaüstü testleri gerçek bir Windows bilgisayara da bağlanabilir: `RDP_LIVE_ADDR` (ör. `192.168.1.10:3389`), `RDP_LIVE_USER` ve `RDP_LIVE_PASSWORD` değişkenlerini verin. Verilmezlerse bu testler atlanır.

Programı sunucu olmadan denemek için demo sunucuyu başlatın ve `127.0.0.1`, port `2222`, kullanıcı `demo`, parola `demo` ile bağlanın:

```sh
go run ./tools/demoserver -root /tmp/demo -local ~/Sites -populate
```

Demo sunucu terminallere de küçük bir benzetim kabuğuyla yanıt verir (`help` komutlarını listeler).

### Proje yapısı

```text
app/                       SwiftUI uygulaması (Swift paketi)
  Sources/Portolan/        pencereler ve görünümler, terminal, Uzak Masaüstü görünümü, düzenleyici, Anahtar Zinciri, çekirdek istemcisi
  Sources/CCore/           Go çekirdeğinin C başlık dosyası
core/bridge/               uygulama ile çekirdek arasındaki JSON API (sözleşme: api.go)
core/cbridge/              C giriş noktaları; libmsccore.a olarak derlenir
core/remote/               SFTP / FTP / FTPS dosya sistemleri, SSH kabuğu, RDP oturumu, sunucu anahtarı ve sertifika denetimi
core/rdp/                  RDP istemci protokolü (TLS, NLA, bitmap'ler, RemoteFX grafik hattı, pano)
core/transfer/             aktarım işleri ve kuyruk
core/syncer/               otomatik klasör eşitleme
core/textenc/              düzenleyici için kodlama ve satır sonları
core/config/               kayıtlı bağlantılar, klasörleri ve ana parola
core/i18n/                 çekirdek mesajlarının çevirileri
core/update/               uygulamanın yeni sürümlerini bulur, indirir, denetler ve kurar
resources/                 Info.plist, uygulama simgesi, uygulama çevirileri (i18n/*.json)
scripts/                   build.sh, run-dev.sh
tools/                     genstrings (çeviriler), mkicns (simge), notices (üçüncü taraf lisansları), demoserver
docs/                      mimari notları, ekran görüntüleri
```

Parçaların birbirine nasıl bağlandığı [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) dosyasında anlatılır.

### Çeviriler

Türkçe metin, gettext tarzında mesaj anahtarıdır.

- **Uygulama metinleri** (Swift, `L("…")`) `resources/i18n/<dil>.json` dosyalarında çevrilir. `go run ./tools/genstrings missing -lang de` eksik Almanca metinleri JSON olarak listeler; `go run ./tools/genstrings check` her dili eksik ya da kullanılmayan girdiler ve uyuşmayan `%@`/`%ld` yer tutucuları için denetler. Derleme de aynı denetimi yapar.
- **Çekirdek mesajları** (Go) `core/i18n/catalog_<dil>.go` dosyalarında çevrilir; `go test ./core/i18n` bunları denetler.

## Kısıtlar

- PuTTY `.ppk` anahtarları doğrudan okunmaz. PuTTYgen'de *Conversions > Export OpenSSH key* ile dönüştürün.
- FTP ve FTPS'te izinler değiştirilemez ve listelenmez.
- FTP yalnızca pasif modda çalışır. Veri bağlantıları, sunucunun bildirdiği adrese değil bağlandığınız adrese yapılır; bu, NAT sorunlarını önler.
- Eşitleme değişiklikleri klasörü tarayarak fark eder; çok büyük klasörlerde bir değişikliğin fark edilmesi 30 saniyeyi bulabilir.
- Uzak Masaüstü'nde ses, sürücü ve yazıcı paylaşımı, birden fazla monitör ve RD Gateway yoktur; fare imleci Windows'taki imlecin şeklini almaz. NLA yalnızca NTLM ile yapılır; NTLM'nin kapatıldığı etki alanlarında oturum açılamaz. Yalnızca TLS'siz eski RDP güvenliğini sunan sunucular desteklenmez.
- Uygulama noter onaylı değildir ve Mac App Store'da yoktur; bkz. [Kurulum](#kurulum).

## Lisans

Portolan, [Commons Clause koşullu Apache License 2.0](LICENSE) ile lisanslanmıştır.

- Programı ücretsiz kullanabilir, kopyalayabilir ve değiştirebilirsiniz; şirket içinde kullanım da buna dahildir.
- Satış hakkı lisansa dahil değildir. Yazılımın kendisini ya da değerini tamamen veya büyük ölçüde ondan alan ücretli bir ürün veya hizmeti (ücretli barındırma ve destek dahil) satmak için yazarın ayrıca izin vermesi gerekir. İletişim: <https://alptekin.sunnetci.net>

Bağlayıcı olan lisans metnidir; bu özet yalnızca kolaylık içindir. Programın kullandığı üçüncü taraf kütüphaneler kendi lisanslarına tabidir.

Bu kütüphanelerin lisans metinleri uygulamayla birlikte gelir: Portolan'ın kendi lisansıyla birlikte **Portolan > Portolan hakkında > Lisanslar** altında ve `Portolan.app/Contents/Resources/Acknowledgements.txt` dosyasında.

---

© 2026 Alptekin Sünnetci · <https://alptekin.sunnetci.net>
