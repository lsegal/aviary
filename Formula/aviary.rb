# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.174'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.174/aviary_v1.0.174_darwin_arm64.tar.gz'
      sha256 '7de64c921bb39de4170dc395cbf1e8760fcfdb085a2278b6a64fbcd05284c5c3'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.174/aviary_v1.0.174_darwin_amd64.tar.gz'
      sha256 'dd588996eef2ab7756ed23d1b9181e9cf021d764f1a3b1ec193d45e77a991667'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.174/aviary_v1.0.174_linux_arm64.tar.gz'
      sha256 'f1b5f5963873bacc964f3472c8459ef7c46807042984d2fc8002edb3204d69b6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.174/aviary_v1.0.174_linux_amd64.tar.gz'
      sha256 'a1a89e6d35a60804fac25a017b3f07a52b95e796e41dbdb64616df8d96475315'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
