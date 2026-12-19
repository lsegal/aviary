# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.239'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.239/aviary_v1.0.239_darwin_arm64.tar.gz'
      sha256 'ee17b05d5c1cd944d57c467d8eeb794728ba4e8e1154f7118492c6d9e5f4bd53'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.239/aviary_v1.0.239_darwin_amd64.tar.gz'
      sha256 '7ea744564afb9e7eaa872e9beec4d56ebae037528fd0e82431842fc95b08c7c3'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.239/aviary_v1.0.239_linux_arm64.tar.gz'
      sha256 'e8a862659f6459549db0476e5777e0895c5ab1886d30375af666d189bafecc4e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.239/aviary_v1.0.239_linux_amd64.tar.gz'
      sha256 '7c98c1d76ea1b4ba9f4e8f7bbf939937b1d928a6148651a930359e6c12eab3fe'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
