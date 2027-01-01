# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.364'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.364/aviary_v1.0.364_darwin_arm64.tar.gz'
      sha256 'ee82974bd61a8e82ade231a8e00e1690a1f4b48ce3cac4c05d0af95ad5c70074'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.364/aviary_v1.0.364_darwin_amd64.tar.gz'
      sha256 '307e92406c92f6458faedd0b908f27477d8a07b5d7ec1d024eba6a5f5f320f3f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.364/aviary_v1.0.364_linux_arm64.tar.gz'
      sha256 '048cb57279ed8b99aa1598b321a303a404339b2e19752f68daba1716636e7577'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.364/aviary_v1.0.364_linux_amd64.tar.gz'
      sha256 'd9b0173133d61817a482f6512e00bdfefe33ce10b5749ae224a0cbac60bca13d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
