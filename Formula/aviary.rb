# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.206'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.206/aviary_v1.0.206_darwin_arm64.tar.gz'
      sha256 '7b2e2fcecb3ebb5bb133a4fbf184a5ad202e56eece0b1a06f015bf75a299083f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.206/aviary_v1.0.206_darwin_amd64.tar.gz'
      sha256 '4c375b6e0cbe8a59c42e74da65b180d573d5f63a496f13ceae38b26e2acbef1f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.206/aviary_v1.0.206_linux_arm64.tar.gz'
      sha256 '4177ebea9968961513ecdfeda65f531f04a154c627bf133e4f413e5dee062d5c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.206/aviary_v1.0.206_linux_amd64.tar.gz'
      sha256 '04d621a183faffbe1f79b7e5659ffcc6800e17482e9887d07bdcc17381accf05'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
