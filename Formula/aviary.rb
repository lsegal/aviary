# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.96'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.96/aviary_v1.0.96_darwin_arm64.tar.gz'
      sha256 '404585d9a46600dd9c1964a68b514ab14fc79f838d885a0b36360f9f05bd95fe'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.96/aviary_v1.0.96_darwin_amd64.tar.gz'
      sha256 '5d8b300ff251fcd632192556b38b2cda02a11d695841347929113ff36e73c320'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.96/aviary_v1.0.96_linux_arm64.tar.gz'
      sha256 '874566e20fb7601f845a2b31ea346c02fbf0905cc55c039e922c4db7fdf8937c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.96/aviary_v1.0.96_linux_amd64.tar.gz'
      sha256 'f6bfc9eb5a7d210119e236bce689f4dc96383eaa30b9c4efd36af83632192b55'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
