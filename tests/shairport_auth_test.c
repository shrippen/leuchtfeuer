// Apple-Challenge von shairport-sync (RSA_MODE_AUTH) mit mbedTLS 3: der Aufruf aus
// tools/patches/shairport-sync-4.3.7-mbedtls3-auth.patch muss eine PKCS#1-v1.5-Signatur ohne Hash liefern
// (00 01 FF.. 00 | Challenge); der Aufruf von 4.3.7 verschluesselt dagegen mit dem oeffentlichen Schluessel.
// Schluessel: der AirPort-Schluessel aus common.c von shairport-sync (dort oeffentlich).
//   tests/shairport_auth_test.sh baut und startet das Programm.
#include <mbedtls/build_info.h>
#include <mbedtls/ctr_drbg.h>
#include <mbedtls/entropy.h>
#include <mbedtls/pk.h>
#include <mbedtls/rsa.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#if MBEDTLS_VERSION_MAJOR != 3
#error "mbedTLS 3 noetig"
#endif

#define CHALLENGE_LEN 32 // Apple-Challenge (16 Byte) + IPv4 (4) + MAC (6), aufgefuellt
#define BUF_LEN 512

static char key[] =
    "-----BEGIN RSA PRIVATE KEY-----\n"
    "MIIEpQIBAAKCAQEA59dE8qLieItsH1WgjrcFRKj6eUWqi+bGLOX1HL3U3GhC/j0Qg90u3sG/1CUt\n"
    "wC5vOYvfDmFI6oSFXi5ELabWJmT2dKHzBJKa3k9ok+8t9ucRqMd6DZHJ2YCCLlDRKSKv6kDqnw4U\n"
    "wPdpOMXziC/AMj3Z/lUVX1G7WSHCAWKf1zNS1eLvqr+boEjXuBOitnZ/bDzPHrTOZz0Dew0uowxf\n"
    "/+sG+NCK3eQJVxqcaJ/vEHKIVd2M+5qL71yJQ+87X6oV3eaYvt3zWZYD6z5vYTcrtij2VZ9Zmni/\n"
    "UAaHqn9JdsBWLUEpVviYnhimNVvYFZeCXg/IdTQ+x4IRdiXNv5hEewIDAQABAoIBAQDl8Axy9XfW\n"
    "BLmkzkEiqoSwF0PsmVrPzH9KsnwLGH+QZlvjWd8SWYGN7u1507HvhF5N3drJoVU3O14nDY4TFQAa\n"
    "LlJ9VM35AApXaLyY1ERrN7u9ALKd2LUwYhM7Km539O4yUFYikE2nIPscEsA5ltpxOgUGCY7b7ez5\n"
    "NtD6nL1ZKauw7aNXmVAvmJTcuPxWmoktF3gDJKK2wxZuNGcJE0uFQEG4Z3BrWP7yoNuSK3dii2jm\n"
    "lpPHr0O/KnPQtzI3eguhe0TwUem/eYSdyzMyVx/YpwkzwtYL3sR5k0o9rKQLtvLzfAqdBxBurciz\n"
    "aaA/L0HIgAmOit1GJA2saMxTVPNhAoGBAPfgv1oeZxgxmotiCcMXFEQEWflzhWYTsXrhUIuz5jFu\n"
    "a39GLS99ZEErhLdrwj8rDDViRVJ5skOp9zFvlYAHs0xh92ji1E7V/ysnKBfsMrPkk5KSKPrnjndM\n"
    "oPdevWnVkgJ5jxFuNgxkOLMuG9i53B4yMvDTCRiIPMQ++N2iLDaRAoGBAO9v//mU8eVkQaoANf0Z\n"
    "oMjW8CN4xwWA2cSEIHkd9AfFkftuv8oyLDCG3ZAf0vrhrrtkrfa7ef+AUb69DNggq4mHQAYBp7L+\n"
    "k5DKzJrKuO0r+R0YbY9pZD1+/g9dVt91d6LQNepUE/yY2PP5CNoFmjedpLHMOPFdVgqDzDFxU8hL\n"
    "AoGBANDrr7xAJbqBjHVwIzQ4To9pb4BNeqDndk5Qe7fT3+/H1njGaC0/rXE0Qb7q5ySgnsCb3DvA\n"
    "cJyRM9SJ7OKlGt0FMSdJD5KG0XPIpAVNwgpXXH5MDJg09KHeh0kXo+QA6viFBi21y340NonnEfdf\n"
    "54PX4ZGS/Xac1UK+pLkBB+zRAoGAf0AY3H3qKS2lMEI4bzEFoHeK3G895pDaK3TFBVmD7fV0Zhov\n"
    "17fegFPMwOII8MisYm9ZfT2Z0s5Ro3s5rkt+nvLAdfC/PYPKzTLalpGSwomSNYJcB9HNMlmhkGzc\n"
    "1JnLYT4iyUyx6pcZBmCd8bD0iwY/FzcgNDaUmbX9+XDvRA0CgYEAkE7pIPlE71qvfJQgoA9em0gI\n"
    "LAuE4Pu13aKiJnfft7hIjbK+5kyb3TysZvoyDnb3HOKvInK7vXbKuU4ISgxB2bB3HcYzQMGsz1qJ\n"
    "2gG0N5hvJpzwwhbhXqFKA4zaaSrw622wDniAK5MlIE0tIAKKP4yxNGjoD2QYjhBGuhvkWKY=\n"
    "-----END RSA PRIVATE KEY-----\0";

static int fails;

static void check(int ok, const char *what) {
  printf("%s: %s\n", ok ? "ok  " : "FAIL", what);
  if (!ok) {
    fails++;
  }
}

// Der Aufruf nach dem Patch (wie shairport-sync 5.6.2).
static int sign_new(mbedtls_pk_context *pk, mbedtls_ctr_drbg_context *drbg, const unsigned char *in,
                    unsigned char *out, size_t *olen) {
  mbedtls_rsa_set_padding(mbedtls_pk_rsa(*pk), MBEDTLS_RSA_PKCS_V15, MBEDTLS_MD_NONE);
  *olen = 0;
  return mbedtls_pk_sign(pk, MBEDTLS_MD_NONE, in, CHALLENGE_LEN, out, mbedtls_pk_get_len(pk), olen,
                         mbedtls_ctr_drbg_random, drbg);
}

// Der Aufruf von 4.3.7 mit mbedTLS 3.
static int sign_old(mbedtls_pk_context *pk, mbedtls_ctr_drbg_context *drbg, const unsigned char *in,
                    unsigned char *out) {
  mbedtls_rsa_set_padding(mbedtls_pk_rsa(*pk), MBEDTLS_RSA_PKCS_V15, MBEDTLS_MD_NONE);
  return mbedtls_rsa_pkcs1_encrypt(mbedtls_pk_rsa(*pk), mbedtls_ctr_drbg_random, drbg, CHALLENGE_LEN, in,
                                   out);
}

// Gueltig, wenn die oeffentliche Operation 00 01 FF.. 00 | Challenge ergibt.
static int is_raw_sig(mbedtls_pk_context *pk, const unsigned char *sig, const unsigned char *chal) {
  unsigned char plain[BUF_LEN];
  size_t len = mbedtls_pk_get_len(pk);
  size_t i = 2;

  if (mbedtls_rsa_public(mbedtls_pk_rsa(*pk), sig, plain) != 0) {
    return 0;
  }
  if (plain[0] != 0x00 || plain[1] != 0x01) {
    return 0;
  }

  while (i < len && plain[i] == 0xFF) {
    i++;
  }
  if (i >= len || plain[i] != 0x00) {
    return 0;
  }

  return len - i - 1 == CHALLENGE_LEN && memcmp(plain + i + 1, chal, CHALLENGE_LEN) == 0;
}

int main(void) {
  mbedtls_pk_context pk;
  mbedtls_entropy_context ent;
  mbedtls_ctr_drbg_context drbg;
  unsigned char chal[CHALLENGE_LEN], sig[BUF_LEN], old[BUF_LEN];
  size_t olen;
  size_t i;

  mbedtls_pk_init(&pk);
  mbedtls_entropy_init(&ent);
  mbedtls_ctr_drbg_init(&drbg);
  if (mbedtls_ctr_drbg_seed(&drbg, mbedtls_entropy_func, &ent, (const unsigned char *)"t", 1) != 0) {
    return 1;
  }
  if (mbedtls_pk_parse_key(&pk, (unsigned char *)key, sizeof(key), NULL, 0, mbedtls_ctr_drbg_random,
                           &drbg) != 0) {
    return 1;
  }
  for (i = 0; i < CHALLENGE_LEN; i++) {
    chal[i] = (unsigned char)(i * 7 + 1);
  }

  check(sign_new(&pk, &drbg, chal, sig, &olen) == 0, "neuer Aufruf liefert 0");
  check(olen == mbedtls_pk_get_len(&pk), "neue Laenge = Schluessellaenge");
  check(mbedtls_pk_verify(&pk, MBEDTLS_MD_NONE, chal, CHALLENGE_LEN, sig, olen) == 0,
        "neue Signatur besteht mbedtls_pk_verify");
  check(is_raw_sig(&pk, sig, chal), "neue Signatur ist 00 01 FF.. 00 | Challenge ohne Hash");

  check(sign_old(&pk, &drbg, chal, old) == 0, "alter Aufruf liefert 0");
  check(mbedtls_pk_verify(&pk, MBEDTLS_MD_NONE, chal, CHALLENGE_LEN, old, mbedtls_pk_get_len(&pk)) != 0,
        "alte Ausgabe besteht die Pruefung nicht");
  check(!is_raw_sig(&pk, old, chal), "alte Ausgabe ist keine Signatur");

  mbedtls_pk_free(&pk);
  mbedtls_ctr_drbg_free(&drbg);
  mbedtls_entropy_free(&ent);
  return fails != 0;
}
