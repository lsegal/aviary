# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.89'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.89/aviary_v1.0.89_darwin_arm64.tar.gz'
      sha256 'd0beeafec57e4e995f8acdefeacae231f94a99d1753d6bf3c19549eab2e6f608'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.89/aviary_v1.0.89_darwin_amd64.tar.gz'
      sha256 'f8a50c2378b2a5a7537a060aebfa86f5746bfa6774e0519c1704676718785a37'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.89/aviary_v1.0.89_linux_arm64.tar.gz'
      sha256 'f06ffe61b33b2d06d631b566e443b43b9a81b25a7ef4d17f73a050cc27e78a53'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.89/aviary_v1.0.89_linux_amd64.tar.gz'
      sha256 '5cfdf4f3c5d735fdda9907b20b49865f05a9a926ddfde124bb7298d156629098'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
