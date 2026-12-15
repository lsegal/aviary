# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.191'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.191/aviary_v1.0.191_darwin_arm64.tar.gz'
      sha256 'a28765a685cc5fc23a0c76d4255704ce3fbb6c9911e5101ab6f19a5734362742'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.191/aviary_v1.0.191_darwin_amd64.tar.gz'
      sha256 '48df2945376a398af2875b998e2660860260e744e4d9944c9925de82291f91ba'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.191/aviary_v1.0.191_linux_arm64.tar.gz'
      sha256 '8fa2019739121fe224f1067811669f2228c3d8c0fa11c7615c633236a64176d3'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.191/aviary_v1.0.191_linux_amd64.tar.gz'
      sha256 '1196f2a583c321b22f007b837d31381a11eae9d988239ec31e62ed6ddff727ac'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
