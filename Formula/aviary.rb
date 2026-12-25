# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.307'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.307/aviary_v1.0.307_darwin_arm64.tar.gz'
      sha256 '68dd580123a8850dfadd3bda196f2146edb680a47913d87e8dfa8e160b836cad'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.307/aviary_v1.0.307_darwin_amd64.tar.gz'
      sha256 'f649f3940f7e47c8d2e119d32515b544a00ffc6fc964cc9cc58201fabee35d8b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.307/aviary_v1.0.307_linux_arm64.tar.gz'
      sha256 '9415e7f1014c7048580ddca014e72c5faec0ae157aa5f4e585734897208f0e0c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.307/aviary_v1.0.307_linux_amd64.tar.gz'
      sha256 '9f81f7cc1838dc5757756612f4ae1f74b8df30e873c7efacec606fc5ba5b9cb7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
