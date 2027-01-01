#!/usr/bin/env bash
# Monta o aplicativo de Android sem Gradle: aapt2, javac, d8 e apksigner.
#   ANDROID_HOME     pasta do SDK, com platforms/android-36 e build-tools/35.0.0
#   PAINEL_ASSINATURA  pasta com painel.jks e senha.txt. Sem ela, cria uma chave de
#                    teste: serve para usar, mas o próximo APK não atualiza este.
# Resultado: celular/apk/painel.apk, que o go build põe dentro do programa.
set -euo pipefail
cd "$(dirname "$0")/android"
sdk="${ANDROID_HOME:-$HOME/AppData/Local/Android/Sdk}"
command -v cygpath > /dev/null && sdk="$(cygpath -m "$sdk")" # no Windows, o Java quer C:/
bt="$sdk/build-tools/35.0.0"
jar="$sdk/platforms/android-36/android.jar"
sep=":"; [ -f "$bt/d8.bat" ] && sep=";"
# Direto pelo Java: os .bat do SDK se perdem com espaço no caminho.
d8() { java -cp "$bt/lib/d8.jar" com.android.tools.r8.D8 "$@"; }
assinar() { java -jar "$bt/lib/apksigner.jar" "$@"; }
versao="${VERSAO:-1}"; nome_versao="${NOME_VERSAO:-0.1.$versao}"
rm -rf saida; mkdir -p saida/{gen,classes,dex,assets}
marca() { sed -n "s/.*\"$1\": *\"\([^\"]*\)\".*/\1/p" ../../marca/marca.json; }
cat > res/values/marca.xml <<X
<?xml version="1.0" encoding="utf-8"?>
<!-- Gerado por montar.sh, de marca/marca.json. -->
<resources>
    <string name="nome">$(marca nome)</string>
    <color name="fundo">$(marca fundo)</color>
    <color name="destaque">$(marca destaque)</color>
    <color name="icone_fundo">#13212E</color>
</resources>
X
sed -e "s/@FUNDO@/$(marca fundo)/g" -e "s/@TINTA@/$(marca tinta)/g" -e "s/@DESTAQUE@/$(marca destaque)/g" assets/ligar.html > saida/assets/ligar.html
fontes=../../web/node_modules/@fontsource-variable
cp $fontes/schibsted-grotesk/files/schibsted-grotesk-latin-wght-normal.woff2 saida/assets/schibsted.woff2
cp $fontes/atkinson-hyperlegible-next/files/atkinson-hyperlegible-next-latin-wght-normal.woff2 saida/assets/atkinson.woff2
"$bt/aapt2" compile --dir res -o saida/res.zip
"$bt/aapt2" link -o saida/base.apk -I "$jar" --manifest AndroidManifest.xml --java saida/gen -A saida/assets \
  --min-sdk-version 26 --target-sdk-version 35 --version-code "$versao" --version-name "$nome_versao" saida/res.zip
javac -encoding UTF-8 -source 17 -target 17 -Xlint:-options -XDstringConcat=inline -classpath "$jar${sep}libs/zxing-core-3.5.3.jar" \
  -d saida/classes $(find src saida/gen -name '*.java')
d8 --release --min-api 26 --lib "$jar" --output saida/dex $(find saida/classes -name '*.class') libs/zxing-core-3.5.3.jar
cp saida/base.apk saida/cru.apk
# O jar do JDK serve de zip, que nem todo computador tem.
(cd saida/dex && jar uf ../cru.apk classes.dex)
"$bt/zipalign" -f -p 4 saida/cru.apk saida/alinhado.apk
chave="${PAINEL_ASSINATURA:-saida/teste}"
if [ ! -f "$chave/painel.jks" ]; then
  mkdir -p "$chave"
  head -c 24 /dev/urandom | base64 | tr -d '/+=\n' > "$chave/senha.txt"
  keytool -genkeypair -keystore "$chave/painel.jks" -storetype PKCS12 -alias painel -keyalg RSA -keysize 3072 -validity 10950 \
    -dname "CN=painel" -storepass:file "$chave/senha.txt" 2> /dev/null
fi
assinar sign --ks "$chave/painel.jks" --ks-pass "file:$chave/senha.txt" --out ../apk/painel.apk saida/alinhado.apk
rm -f ../apk/painel.apk.idsig
assinar verify --min-sdk-version 26 --print-certs ../apk/painel.apk | head -3
ls -l ../apk/painel.apk
