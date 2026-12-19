# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.226'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.226/aviary_v1.0.226_darwin_arm64.tar.gz'
      sha256 'bca934d5e30a6a833b24d024be60e731bfd638badb332c60d6bc9f14776ab40c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.226/aviary_v1.0.226_darwin_amd64.tar.gz'
      sha256 'ab4f8d78935b0be16e319dda18e2f213acfa9626989670fab257a1347a0cb8a1'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.226/aviary_v1.0.226_linux_arm64.tar.gz'
      sha256 '8a7b8575bfd7dd0d46ba183518fa54c4ae58a7824ca704d4f982a217bf836370'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.226/aviary_v1.0.226_linux_amd64.tar.gz'
      sha256 '84db14066df150f90d1513c7624310710b177950d77f6c2f97caa462ac6a4fcb'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
