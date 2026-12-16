<p align="center">
  <img src="docs/images/icon.png" width="128" height="128" alt="Portolan nişanı">
</p>

<h1 align="center">Portolan</h1>

<p align="center"><strong>SFTP · FTP · FTPS · SSH · RDP</strong></p>

<p align="center">
  <a href="https://github.com/alptekinsunnetci/Portolan/releases/latest"><img alt="Son versiya" src="https://img.shields.io/github/v/release/alptekinsunnetci/Portolan?label=release&color=1f5c9e"></a>
  <a href="https://github.com/alptekinsunnetci/Portolan/actions/workflows/build.yml"><img alt="Yığım" src="https://github.com/alptekinsunnetci/Portolan/actions/workflows/build.yml/badge.svg?branch=main"></a>
  <img alt="macOS 13 və ya daha yeni" src="https://img.shields.io/badge/macOS-13%2B-0a1836?logo=apple&logoColor=white">
  <img alt="Apple silicon və Intel" src="https://img.shields.io/badge/Apple%20silicon%20%2B%20Intel-universal-2c77c4">
  <a href="LICENSE"><img alt="Lisenziya" src="https://img.shields.io/badge/license-Apache%202.0%20%2B%20Commons%20Clause-555555"></a>
</p>

<p align="center">
  <a href="README.md">English</a> · <a href="README.tr.md">Türkçe</a> · <a href="README.de.md">Deutsch</a> · <a href="README.ru.md">Русский</a> · <strong>Azərbaycanca</strong>
</p>

macOS üçün yerli (native) **SFTP, FTP və FTPS** klienti, **SSH terminalı** və **Uzaq Masaüstü (RDP)** ilə. Bir neçə serveri eyni anda açıq saxlayır; hər birinin öz köçürmə növbəsi var. Bundan əlavə, uzaq mətn faylları üçün daxili redaktor, avtomatik qovluq sinxronlaşdırması və saxlanmış bağlantıları səliqəli saxlamaq üçün qovluqlar da var.

Adını orta əsr dənizçilərinin limandan limana yol tapmaq üçün istifadə etdiyi portolan xəritələrindən götürür; nişandakı külək gülü də bu xəritələrdəndir. Proqramın əvvəlki adı macSFTPClient idi; bax: [macSFTPClient-dən keçid](#macsftpclient-dən-keçid).

![Əsas pəncərə](docs/images/main-az.png)

Versiya **1.3** · macOS 13 Ventura və ya daha yeni · Apple silicon və Intel (universal proqram) · Go şəbəkə nüvəli SwiftUI proqramı; başqa icra mühiti quraşdırmaq lazım deyil

Windows versiyası: [netio.winSftpClient](https://github.com/alptekinsunnetci/winSftpClient).

## Xüsusiyyətlər

- **Protokollar**

  | Protokol | Standart port | Qeydlər |
  | --- | --- | --- |
  | SFTP | 22 | SSH üzərindən. Parol və ya OpenSSH şəxsi açarı (parollu və ya parolsuz). |
  | FTP | 21 | Şifrələnmir: parol və fayllar şəbəkədə açıq mətn kimi ötürülür. |
  | FTPS, aşkar (AUTH TLS) | 21 | Açıq mətnlə başlayır, sonra TLS-ə keçir. |
  | FTPS, qeyri-aşkar | 990 | Əvvəldən TLS. |
  | SSH (terminal) | 22 | Yalnız terminal; fayl köçürmə yoxdur. Parol və ya OpenSSH şəxsi açarı. |
  | Uzaq Masaüstü (RDP) | 3389 | Seans pəncərəsində Windows masaüstü. TLS və şəbəkə səviyyəsində autentifikasiya (NLA); mübadilə buferindəki mətn hər iki istiqamətdə. |

- **Eyni anda bir neçə seans.** Hər bağlantı yan paneldə bir seansdır və öz köçürmə növbəsi, sinxronlaşdırma qaydaları və jurnalı var. Eyni server bir neçə dəfə açıla bilər.
- **İki panelli fayl meneceri.** Solda bu Mac, sağda server. Faylların adını dəyişə, onları silə, qovluq yarada, yolu kopyalaya və yerli elementləri Finder-də göstərə bilərsiniz. SFTP-də `chmod` da mümkündür. Sildiyiniz yerli elementlər Zibil qutusuna (Trash) köçürülür.
- **Sürüklə və burax.** Faylları Finder-dən və ya sol paneldən server panelinə buraxsanız, onlar serverə yüklənir. Serverdəki faylları sol panelə sürükləsəniz, onlar endirilir.
- **Köçürmə növbəsi.** Fayl və qovluqları yükləyin və endirin; gediş, sürət və qalan vaxt göstərilir. Tapşırıqları ləğv etmək və ya yenidən cəhd etmək olar. Hər hansı fayl üzərinə yazılmazdan əvvəl üzərinə yazmağı, buraxmağı və ya yalnız ölçüsü fərqli olan faylları göndərməyi seçə bilərsiniz; bu, yarımçıq qalmış qovluq köçürməsini davam etdirmək üçün faydalıdır. Dəyişdirilmə vaxtları qorunur.
- **Uzaq fayl redaktoru.** Serverdəki istənilən mətn faylını redaktə edib geri yadda saxlayın: `.php`, `.asp`, `.aspx`, `.py`, `.go`, `.txt`, `.json`, `.xml`, `.conf` və başqaları. Kodlaşdırma və sətir sonları qorunur. Bax: [Uzaq fayl redaktoru](#uzaq-fayl-redaktoru).
- **Avtomatik qovluq sinxronlaşdırması.** Bu Mac-dəki qovluqda edilən dəyişikliklər serverdəki qovluğa göndərilir. Bax: [Avtomatik qovluq sinxronlaşdırması](#avtomatik-qovluq-sinxronlaşdırması).
- **SSH terminalı.** Daxili terminal: yalnız terminal olan SSH bağlantısı açın və ya SFTP bağlantısında **Terminal** düyməsi ilə, eyni girişdən istifadə edərək terminal açın. Bax: [SSH terminalı](#ssh-terminalı).
- **Uzaq Masaüstü.** Windows kompüterlərinə və serverlərinə RDP ilə qoşulun. Masaüstü pəncərəyə sığır, ⌘ Ctrl kimi işləyir, bir tərəfdə kopyalanan mətn digər tərəfdə yapışdırıla bilər. Bax: [Uzaq Masaüstü](#uzaq-masaüstü).
- **Saxlanmış bağlantılar üçün qovluqlar.** Saxlanmış bağlantıları müştəriyə və ya layihəyə görə qovluqlara və alt qovluqlara ayırın, sürükləyərək köçürün. Bax: [Qovluqlar](#qovluqlar).
- **Proqramın içindən yeniləmə.** Portolan menyusundakı *Yeniləmələri yoxla…* yenilikləri göstərir və yeni versiyanı yoxladıqdan sonra quraşdırır; Portolan gündə bir dəfə özü də yoxlayır. Bax: [Yeniləmə](#yeniləmə).
- **Avtomatik yenidən qoşulma.** Bağlantı qırılarsa, proqram 2 san. sonra yenidən cəhd edir; gözləmə müddəti hər dəfə iki qat artır, ən çoxu 1 dəq. olur. Yanlış paroldan və ya rədd edilmiş açardan sonra yenidən cəhd edilmir.
- **Serverin yoxlanılması.** SSH server açarları və etibarlı olmayan FTPS sertifikatları ilk istifadədə təsdiq üçün göstərilir. Sonradan dəyişsələr, xəbərdarlıq görünür və standart seçim "Rədd et" olur.
- **Parollar Açar zəncirində.** Saxlanmış parollar və açar parolları macOS Açar zəncirində (Keychain) saxlanılır, proqramın fayllarına heç vaxt yazılmır. İstəyə bağlı əsas parol bütün bağlantı siyahısını şifrələyir. Bax: [Təhlükəsizlik](#təhlükəsizlik).
- **Beş dil.** Türkçe, English, Deutsch, Русский və Azərbaycanca. Proqram macOS dilinizə uyğunlaşır; *Parametrlər (Settings) > Ümumi > Dil* yalnız bu proqramın dilini dəyişir.

## Ekran görüntüləri

| Uzaq fayl redaktoru (türkcə mətnli UTF-8 faylı) | Avtomatik qovluq sinxronlaşdırması |
| --- | --- |
| ![Redaktor](docs/images/editor.png) | ![Sinxronlaşdırma](docs/images/sync.png) |
| **Bağlantı parametrləri** | **Əsas parol sorğusu** |
| ![Bağlantı](docs/images/connection.png) | ![Kilidin açılması](docs/images/unlock.png) |
| **Proqram yeniləməsi** | **Portolan haqqında** |
| ![Proqram yeniləməsi](docs/images/update.png) | ![Portolan haqqında](docs/images/about.png) |

**SSH terminalı**: terminalı ilə birlikdə SSH bağlantısı

![SSH terminalı](docs/images/terminal.png)

Əsas pəncərə digər dillərdə: [English](docs/images/main-en.png) · [Türkçe](docs/images/main-tr.png) · [Deutsch](docs/images/main-de.png) · [Русский](docs/images/main-ru.png)

## Quraşdırma

### Homebrew ilə

```bash
brew install --cask alptekinsunnetci/tap/portolan
```

Homebrew endirilən faylı SHA-256 yoxlama cəmi ilə yoxlayır, cask isə karantin işarəsini silir. Buna görə proqram aşağıda təsvir olunan Gatekeeper xəbərdarlığı olmadan açılır. Sonra:

```bash
brew upgrade --cask portolan                 # yenilə
brew uninstall --cask portolan               # sil, parametrlər qalsın
brew uninstall --zap --cask portolan         # bağlantıları və parametrləri də sil
```

Proqram silindikdən sonra saxlanmış parollar Açar zəncirində qalır; əvvəlcə onları *Parametrlər > Təhlükəsizlik > Saxlanmış parolları Açar zəncirindən sil…* ilə silin.

### Disk təsvirindən (dmg)

1. [Releases](https://github.com/alptekinsunnetci/Portolan/releases/latest) səhifəsindən `Portolan-<versiya>.dmg` faylını endirin, açın və **Portolan** proqramını **Proqramlar** (Applications) qovluğuna sürükləyin.
2. Proqram Apple Developer ID ilə imzalanmayıb və notarizasiyadan (notarization) keçməyib, buna görə endirilmiş nüsxənin ilk açılışında macOS proqramı yoxlaya bilmədiyini bildirir və onu açmır. Xəbərdarlığı proqramı Zibil qutusuna köçürmədən bağlayın, sonra:
   - **Sistem Parametrləri > Məxfilik və Təhlükəsizlik** (System Settings > Privacy & Security) bölməsini açın, aşağıda Portolan haqqındakı mesaja qədər sürüşdürün, **Open Anyway** düyməsini basın və parolunuzla təsdiqləyin; və ya
   - yalnız macOS 13 və 14-də: Finder-də Control düyməsini basılı saxlayaraq proqrama klikləyin, **Open** seçin, sonra yenə **Open** seçin; və ya
   - Terminal-da: `xattr -dr com.apple.quarantine /Applications/Portolan.app`

   Bu yalnız bir dəfə lazımdır. Özünüz [kompilyasiya etdiyiniz](#kompilyasiya) nüsxə bu addım olmadan açılır.

### Yeniləmə

Portolan 1.3 versiyasından başlayaraq özünü yeniləyir. **Portolan > Yeniləmələri yoxla…** (və ya *Parametrlər > Ümumi* bölməsindəki düymə) GitHub-dan ən yeni buraxılışı soruşur və onun buraxılış qeydlərini göstərir. Sonra **Yenilə** düyməsi:

1. disk təsvirini endirir və onu buraxılışla birlikdə dərc edilən SHA-256 yoxlama cəmi (`SHA256SUMS.txt`) və GitHub-ın fayl yüklənərkən hesabladığı yoxlama cəmi ilə müqayisə edir;
2. tətbiqi təsvirdən çıxarır, onun paket identifikatorunu, versiyasını və kod imzasını yoxlayır;
3. çıxışdan əvvəl adi sualları verir (davam edən ötürmələr, yadda saxlanmamış fayllar), yeni tətbiqi köhnəsinin yerinə qoyur və yenidən açır.

Hesabınız Portolan-ın olduğu qovluğa yaza bilmirsə, macOS administrator parolunu soruşur. Portolan açıq olduqda gündə bir dəfə özü də yoxlayır və yeni versiya varsa pəncərəni göstərir; *Parametrlər > Ümumi > Yeniləmələri avtomatik yoxla* bunu söndürür. Yoxlama zamanı GitHub-a IP ünvanınız və Portolan-ın versiyasından başqa heç nə getmir. Homebrew ilə quraşdırmısınızsa, `brew upgrade --cask portolan` əvvəlki kimi işləyir.

### macSFTPClient-dən keçid

Portolan macSFTPClient-in yeni adıdır. İlk açılışda köhnə proqramdan qalanları götürür: bağlantılar və parametrlər (`~/Library/Application Support/macSFTPClient` qovluğu `…/Portolan` olaraq köçürülür), proqramın seçimləri və Açar zəncirində saxlanmış parollar. Hər parol ilk dəfə lazım olanda köçürülür; macOS bir dəfə Portolan-ın ondan istifadə edib-etməyəcəyini soruşa bilər. Şifrələnmiş bağlantı siyahısı eyni əsas parolla açılır. Sonra köhnə macSFTPClient.app proqramını silin: köçürmədən sonra o, boş siyahı ilə açılardı.

Homebrew istifadə edirsinizsə, parametrlər qalsın deyə köhnə cask-ı `--zap` olmadan silin, sonra yenisini quraşdırın:

```bash
brew uninstall --cask macsftpclient
brew install --cask alptekinsunnetci/tap/portolan
```

## İşə başlama

1. **Yeni bağlantı…** (⌘N) düyməsini basın. Protokolu seçin, sonra serveri, istifadəçini və parolu (və ya açarı) daxil edin.
2. Seans açmaq üçün yan paneldəki saxlanmış bağlantıya iki dəfə klikləyin (və ya ⌘O basın).
3. İstənilən tərəfdə faylları seçin və **Yüklə** və ya **Endir** düyməsini basın, onları digər tərəfə sürükləyin və ya üzərinə iki dəfə klikləyin. Serverdəki mətn faylına iki dəfə kliklədikdə o, redaktorda açılır.

| Düymə | Əməl |
| --- | --- |
| İki dəfə klik / ⌘↓ | Qovluğu aç və ya seçilənləri digər tərəfə köçür |
| ⌘⌫ | Sil (yerli elementlər Zibil qutusuna köçürülür) |
| ⌘R | Yenilə |
| ⇧⌘. | Bu Mac-dəki gizli faylları göstər |
| ⌘N | Yeni bağlantı |
| ⇧⌘N | Saxlanmış bağlantılar üçün yeni qovluq |
| ⌘O | Seçilmiş saxlanmış bağlantını aç |
| ⇧⌘W | Seansı bağla |
| ⌘T | Seçilmiş seansda yeni terminal |
| ⌘, | Parametrlər (Settings) |

## Uzaq fayl redaktoru

Server panelində mətn faylına iki dəfə klikləyin və ya sağ klikləyib **Redaktə et** seçin. Fayl öz pəncərəsində açılır, buna görə eyni anda bir neçə faylı redaktə edə bilərsiniz.

- **Kodlaşdırma tanınır və qorunur.** Dəstəklənənlər: UTF-8 (BOM ilə və ya BOM-suz), UTF-16 LE/BE, Windows-1254 və ISO-8859-9 (türk), Windows-1252, ISO-8859-1, ISO-8859-15 və Mac OS Roman (Qərbi Avropa), Windows-1251, KOI8-R və CP866 (kiril), Windows-1250 və Windows-1257. Düzgün UTF-8 olmayan fayllar proqram dilinin köhnə kod səhifəsi ilə oxunur (türk və Azərbaycan dilləri üçün Windows-1254, rus dili üçün Windows-1251, digər dillər üçün Windows-1252). Fayl eyni kodlaşdırma ilə yadda saxlanılır, buna görə `ç ğ ı İ ö ş ü` və digər bütün simvollar olduğu kimi qalır.
- **Sətir sonları qorunur.** LF, CRLF və köhnə Mac CR dəstəklənir. Qarışıq sətir sonları barədə məlumat verilir.
- **Kodlaşdırma və Sətir sonu menyuları.** Başqa kodlaşdırma seçdikdə fayl ya həmin kodlaşdırma ilə yenidən açılır (səhv təxmin edilibsə), ya da yadda saxlanarkən ona çevrilir, məsələn, Windows-1254-dən UTF-8-ə. Sətir sonu menyusu LF, CRLF və CR arasında çevirir.
- **Qoruyucu tədbirlər.**
  - Seçilmiş kodlaşdırmada olmayan simvol varsa (məsələn, Windows-1254-də `ə`), yadda saxlama dayanır, sətir və sütun göstərilir və faylı UTF-8 kimi yadda saxlamaq təklif olunur.
  - Siz açdıqdan sonra fayl serverdə dəyişibsə, üzərinə yazmazdan əvvəl sizdən soruşulur.
  - Fayl bayt-bayt eyni şəkildə oxunub geri yazıla bilmirsə, redaktor xəbərdarlıq edir.
  - Binar fayllar və 10 MB-dan böyük fayllar açılmır.
  - Yadda saxlanmamış dəyişikliklər varkən pəncərəni bağlasanız və ya proqramdan çıxsanız, əvvəlcə təsdiq soruşulur.
- **Yerində yadda saxlama.** Fayl olduğu yerə yazılır, buna görə serverdəki icazələri və sahibi dəyişmir. Yadda saxlama alınmazsa, mətniniz pəncərədə qalır və yenidən cəhd edə bilərsiniz.
- **Sadə mətn.** Ağıllı dırnaqlar, ağıllı tirelər, mətn əvəzləməsi və orfoqrafiya düzəlişi söndürülüb, buna görə kod tam yazdığınız kimi yadda saxlanılır.
- **Qısayollar.** ⌘S Yadda saxla · ⌘F Tap · ⌥⌘F Tap və əvəz et · ⌘G Növbətini tap · ⌘Z Geri qaytar.

## Avtomatik qovluq sinxronlaşdırması

Seansda aşağıdakı **Sinxronlaşdırma** vərəqini açın və **Qayda əlavə et…** düyməsini basın.

- **Kompüterdəki qovluq**: izlənəcək qovluq.
- **Serverdəki qovluq**: dəyişikliklərin göndəriləcəyi qovluq. Yoxdursa, yaradılır.
- **Tam güzgü** (istəyə bağlı): kompüterdə silinən və ya adı dəyişdirilən elementlər serverdə də silinir və ya adı dəyişdirilir.
- **İstisnalar**: `;` ilə ayrılmış ad şablonları, məsələn, `*.tmp; .git; node_modules`. Qovluq şablona uyğun gələrsə, onun içindəki hər şey buraxılır. `.DS_Store` və geniş yayılmış müvəqqəti fayllar standart olaraq buraxılır.
- **Bu bağlantı açılanda avtomatik başlat**: qayda bağlantı açılanda işə düşür.

Qayda başlayanda əvvəlcə iki qovluğu müqayisə edir və serverdə çatışmayan və ya fərqli olan faylları göndərir. Sonra kompüterdəki qovluğu təxminən saniyədə bir dəfə skan edərək izləyir; çox böyük qovluqlar daha seyrək, lakin ən azı 30 saniyədə bir skan edilir. Dəyişiklik aşkar edildikdən təxminən bir saniyə sonra göndərilir. Daim dəyişən fayl ən azı 10 saniyədə bir göndərilir.

- Sinxronlaşdırma **birtərəflidir**: bu Mac-dən serverə.
- Tam güzgü olmadan serverdə heç nə silinmir.
- Bağlantı qırılarsa, dəyişikliklər toplanır. Yenidən qoşulduqdan sonra qovluqlar yenidən müqayisə olunur, buna görə heç nə nəzərdən qaçmır. **İndi sinxronlaşdır** düyməsi müqayisəni istədiyiniz anda aparır.
- Kompüterdəki qovluq boş görünürsə, serverdəki isə boş deyilsə, heç nə silinmir. Bu, məsələn, xarici disk çıxarıldıqda serveri qoruyur. Tam güzgü `/` və ya ev qovluğu üçün qurula bilməz.

## SSH terminalı

- **Açmağın iki yolu.** *SSH — terminal (əmr sətri)* tipli bağlantı qoşulan kimi fayl panelləri əvəzinə terminal göstərir. SFTP bağlantısında alətlər panelindəki **Terminal** düyməsi (və ya *Fayl > Yeni terminal*, ⌘T) eyni SSH bağlantısı üzərindən, yenidən daxil olmadan terminal pəncərəsi açır. SSH bağlantısında vərəqlər şəklində bir neçə terminal ola bilər.
- **Terminal** xterm ilə uyğun [SwiftTerm](https://github.com/migueldeicaza/SwiftTerm) komponentidir: rənglər, UTF-8 mətn, siçanla seçim, 10 000 sətirlik tarixçə və `nano`, `vim`, `htop` kimi tam ekran proqramlar. Pəncərənin ölçüsü dəyişdikcə serverə bildirilir. Option düyməsi türk və alman klaviaturalarında `@`, `[`, `|`, `{` və `}` kimi simvolları yazır; Meta kimi istifadə olunmur.
- **Qabıq başa çatanda** terminal səbəbini yazır: `exit`, çıxış kodu və ya kəsilən bağlantı. Return (və ya **Qabığı yenidən başlat**) yeni qabıq açır. Bağlantı kəsiləndə SSH bağlantısının terminalı seans yenidən qoşulanda yeni qabıq açır; SFTP bağlantısının terminal pəncərəsi **Yenidən qoşul** düyməsini göstərir.
- **Bağlama.** Terminal pəncərəsini və ya vərəqini bağlamaq onun qabığını bitirir. Seans bağlananda, soruşduqdan sonra onun terminalları da bağlanır.

## Uzaq Masaüstü

1. **Yeni bağlantı…** düyməsinə klikləyin, **RDP — Windows Uzaq Masaüstü** seçin və kompüterin adını və ya ünvanını, istifadəçini və parolu daxil edin. Domen hesabı üçün istifadəçini `DOMEN\istifadəçi` şəklində yazın.
2. İstəyə bağlı parametrlər:
   - **Ekran ayırdetməsi**: *Pəncərə ölçüsü* (qoşularkən pəncərənin ölçüsü; standart) və ya 1920 × 1080 kimi sabit ölçü.
   - **Klaviatura düzümü (Windows)**: standart olaraq Mac-də hazırda seçilmiş klaviatura düzümü ilə eynidir. Düymələr mövqelərinə görə göndərilir, simvolları isə Windows yaradır; ona görə Windows-dakı düzüm yazdığınız düzümlə eyni olmalıdır.
   - **Sürətli qrafika**: yavaş bağlantılar üçün 16 bit rəng və klassik bitmap-lər. Söndürüləndə görüntü RDP 8 qrafika konveyeri (RemoteFX) ilə tam rəngdə gəlir.
3. İlk dəfə kompüterin sertifikatı FTPS-də olduğu kimi təsdiq üçün göstərilir; Windows kompüterlərində adətən özü-özünə imzalanmış sertifikat olur.

![Uzaq Masaüstü bağlantısının parametrləri](docs/images/connection-rdp.png)

Seansda:

- Masaüstü pəncərəyə sığacaq şəkildə miqyaslanır. Pəncərənin ölçüsünü dəyişdikdən sonra **Pəncərəyə sığdır** yeni ölçü ilə yenidən qoşulur; Windows seansınız və açıq proqramlarınız qalır.
- ⌘ Ctrl kimi işləyir: ⌘C, ⌘V, ⌘X, ⌘A, ⌘Z, ⌘S və digərləri Windows-da Ctrl-in etdiyini edir. Təkcə ⌘ düyməsini basmaq Başlat menyusunu açır. ⌘Q, ⌘H və ⌘, Mac-də qalır. Masaüstünün üstündəki zolaqda **Başlat menyusu** və **Ctrl+Alt+Del** düymələri var.
- Mac-də kopyalanan mətni Windows-da yapışdırmaq olar, əksinə də.
- Bağlantı qırılarsa, digər protokollarda olduğu kimi yenidən qoşulur. Seansı Windows özü bitiribsə (sistemdən çıxılıb, başqa istifadəçi daxil olub, boş qalma vaxtı bitib), səbəb göstərilir və yenidən qoşulmur.

## Qovluqlar

Saxlanmış bağlantıları qovluqlara, qovluqları isə alt qovluqlara ayırmaq olar: müştəriyə, layihəyə və ya mühitə görə.

- Yeni qovluq: ⇧⌘N, yan paneldə *Saxlanmış bağlantılar* başlığının yanındakı qovluq düyməsi və ya bağlantı parametrlərində *Yeni qovluq…*.
- Bağlantıları və qovluqları köçürmək üçün onları bir qovluğun üzərinə, ən üst səviyyəyə köçürmək üçün isə *Saxlanmış bağlantılar* başlığının üzərinə sürükləyin. Sağ klikləyib **Qovluğa köçür** də seçə bilərsiniz; bu, bir neçə seçilmiş bağlantı üçün də işləyir.
- Qovluğa sağ klikləyərək onun adını dəyişə, onu silə və ya içində alt qovluq ya da yeni bağlantı yarada bilərsiniz. Qovluğu silmək heç bir bağlantını silmir: içindəkilər bir səviyyə yuxarı köçürülür.
- Axtarış sahəsi bütün qovluqlardakı bağlantıları tapır. Bağlanmış qovluqlar növbəti açılışda da bağlı qalır.
- Əsas parol varsa, qovluq adları da siyahının qalanı ilə birlikdə şifrələnir.

## Təhlükəsizlik

Parametrlər `~/Library/Application Support/Portolan` qovluğunda saxlanılır (*Parametrlər (Settings) > Ümumi*).

| Nə | Necə qorunur |
| --- | --- |
| Qovluq | Onu yalnız sizin macOS hesabınız aça bilər (`0700` rejimi; fayllar `0600`). |
| Saxlanmış parollar və açar parolları | **macOS Açar zəncirində** (Keychain) saxlanılır (xidmət adı `net.sunnetci.Portolan`), proqramın fayllarına heç vaxt yazılmır. Yalnız müvafiq qutunu işarələdikdə yadda saxlanılır; əks halda hər dəfə soruşulur və heç nə yazılmır. |
| Bağlantı siyahısı (`sessions.json`): serverlər, istifadəçilər və qovluqlar | Standart olaraq oxuna bilən JSON. **Əsas parol** təyin edildikdə (*Parametrlər > Təhlükəsizlik*) bütün fayl **AES-256-GCM** ilə şifrələnir; açar paroldan **Argon2id** ilə törədilir. Proqram hər açılışda parolu soruşur. |
| Etibar edilən SSH açarları və FTPS sertifikatları (`known_hosts`, `known_certs`) | Server adları OpenSSH-in `HashKnownHosts` ilə etdiyi kimi **heş** şəklində saxlanılır. |

*Parametrlər > Təhlükəsizlik > Saxlanmış parolları Açar zəncirindən sil…* bütün saxlanmış parolları bir addımda silir.

Qalan risklər: öz hesabınızda işləyən zərərli proqram sizin oxuya bildiyiniz hər şeyi oxuya və ya basdığınız düymələri qeydə ala bilər. Adi FTP parolu şifrələnmədən göndərir, buna görə SFTP və ya FTPS seçin. Unudulmuş əsas parolu bərpa etmək mümkün deyil. Proqram şifrələnmiş faylı kənara qoyub boş siyahı ilə başlaya bilər.

## Kompilyasiya

macOS 13 və ya daha yeni, Xcode 16 və ya daha yeni (və ya onun Command Line Tools paketi: `xcode-select --install`) və Go 1.26 və ya daha yeni versiya tələb olunur. İlk kompilyasiya SwiftTerm paketini Swift Package Manager ilə yükləyir.

```sh
bash scripts/build.sh              # build/Portolan.app və build/Portolan-<versiya>.dmg
bash scripts/build.sh --universal  # Apple silicon + Intel
bash scripts/run-dev.sh            # debug yığımı; jurnalı görmək üçün Terminal-dan başladılır
```

Skript Go nüvəsini statik kitabxana (`libmsccore.a`) kimi kompilyasiya edir, tərcümələri yaradır, `app/` qovluğundakı Swift paketini kompilyasiya edir, proqram paketini (app bundle) yığır, ad-hoc imzalayır və disk obrazını hazırlayır. Seçimləri `bash scripts/build.sh --help` göstərir. GitHub Actions hər push zamanı universal disk obrazını kompilyasiya edir (`.github/workflows/build.yml`).

Go testləri real SSH/SFTP və FTP/FTPS serverlərini proses daxilində işə salır. Onlar istənilən platformada işləyir:

```sh
go test ./...
```

Uzaq Masaüstü testləri həqiqi Windows kompüterinə də qoşula bilər: `RDP_LIVE_ADDR` (məsələn, `192.168.1.10:3389`), `RDP_LIVE_USER` və `RDP_LIVE_PASSWORD` dəyişənlərini verin. Onlar olmadıqda bu testlər ötürülür.

Proqramı serversiz sınamaq üçün demo serveri işə salın. Sonra `127.0.0.1`, port `2222`, istifadəçi `demo`, parol `demo` ilə qoşulun:

```sh
go run ./tools/demoserver -root /tmp/demo -local ~/Sites -populate
```

Demo server terminallara da kiçik simulyasiya edilmiş qabıqla cavab verir (`help` onun əmrlərini göstərir).

### Layihənin strukturu

```text
app/                       SwiftUI proqramı (Swift paketi)
  Sources/Portolan/        pəncərələr və görünüşlər, terminal, Uzaq Masaüstü görünüşü, redaktor, Açar zənciri, nüvənin klienti
  Sources/CCore/           Go nüvəsinin C başlıq faylı
core/bridge/               proqram ilə nüvə arasında JSON API (müqavilə: api.go)
core/cbridge/              C giriş nöqtələri; libmsccore.a kimi kompilyasiya olunur
core/remote/               SFTP / FTP / FTPS fayl sistemləri, SSH qabığı, RDP seansı, server açarı və sertifikat yoxlaması
core/rdp/                  RDP klient protokolu (TLS, NLA, bitmap-lər, RemoteFX qrafika konveyeri, mübadilə buferi)
core/transfer/             köçürmə tapşırıqları və növbə
core/syncer/               avtomatik qovluq sinxronlaşdırması
core/textenc/              redaktor üçün kodlaşdırmalar və sətir sonları
core/config/               saxlanmış bağlantılar, onların qovluqları və əsas parol
core/i18n/                 nüvə mesajlarının tərcümələri
core/update/               tətbiqin yeni versiyalarını tapır, endirir, yoxlayır və quraşdırır
resources/                 Info.plist, proqram ikonu, proqramın tərcümələri (i18n/*.json)
scripts/                   build.sh, run-dev.sh
tools/                     genstrings (tərcümələr), mkicns (ikon), notices (üçüncü tərəf lisenziyaları), demoserver
docs/                      arxitektura qeydləri, ekran görüntüləri
```

Hissələrin bir-biri ilə necə əlaqələndiyi [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) faylında izah olunur.

### Tərcümələr

Türkcə mətn gettext üslubunda mesaj açarıdır.

- **Proqram mətnləri** (Swift, `L("…")`) `resources/i18n/<dil>.json` fayllarında tərcümə olunur. `go run ./tools/genstrings missing -lang de` çatışmayan alman dili mətnlərini JSON kimi siyahıya alır; `go run ./tools/genstrings check` hər dili çatışmayan və ya istifadə olunmayan girişlər və uyğun gəlməyən `%@`/`%ld` yer tutucuları baxımından yoxlayır. Kompilyasiya da eyni yoxlamanı aparır.
- **Nüvə mesajları** (Go) `core/i18n/catalog_<dil>.go` fayllarında tərcümə olunur; `go test ./core/i18n` onları yoxlayır.

## Məhdudiyyətlər

- PuTTY `.ppk` açarları birbaşa oxunmur. Onları PuTTYgen-də *Conversions > Export OpenSSH key* ilə çevirin.
- FTP və FTPS-də icazələri dəyişmək olmur və onlar siyahıda göstərilmir.
- FTP yalnız passiv rejimdə işləyir. Məlumat bağlantıları serverin elan etdiyi ünvana deyil, qoşulduğunuz ünvana açılır; bu, NAT problemlərinin qarşısını alır.
- Sinxronlaşdırma dəyişiklikləri qovluğu skan edərək aşkar edir, buna görə çox böyük qovluqlarda dəyişikliyin aşkar edilməsi 30 saniyəyə qədər çəkə bilər.
- Uzaq Masaüstündə səs, disk və printer paylaşımı, bir neçə monitor və RD Gateway yoxdur; siçan göstəricisi Windows-dakı göstəricinin formasını almır. NLA yalnız NTLM ilə işləyir, ona görə NTLM-in söndürüldüyü domenlərdə giriş alınmır. Yalnız TLS-siz köhnə RDP təhlükəsizliyini təklif edən serverlər dəstəklənmir.
- Proqram notarizasiyadan keçməyib və Mac App Store-da yoxdur; bax: [Quraşdırma](#quraşdırma).

## Lisenziya

Portolan [Commons Clause şərti ilə Apache License 2.0](LICENSE) lisenziyası ilə yayılır.

- Proqramı pulsuz istifadə edə, köçürə və dəyişdirə bilərsiniz; şirkət daxilində istifadə də buna daxildir.
- Satış hüququ lisenziyaya daxil deyil. Proqramın özünü və ya dəyəri tamamilə və ya əsasən ondan gələn ödənişli məhsul və ya xidməti (ödənişli hostinq və dəstək daxil olmaqla) satmaq üçün müəllifin ayrıca icazəsi lazımdır. Əlaqə: <https://alptekin.sunnetci.net>

Hüquqi qüvvəyə lisenziya mətni malikdir; bu xülasə yalnız rahatlıq üçündür. Proqramın istifadə etdiyi üçüncü tərəf kitabxanaları öz lisenziyalarına tabedir.

Onların lisenziya mətnləri tətbiqlə birlikdə gəlir: Portolan-ın öz lisenziyası ilə birlikdə **Portolan > Portolan haqqında > Lisenziyalar** bölməsində və `Portolan.app/Contents/Resources/Acknowledgements.txt` faylında.

---

© 2026 Alptekin Sünnetci · <https://alptekin.sunnetci.net>
