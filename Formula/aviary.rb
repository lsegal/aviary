# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.159'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.159/aviary_v1.0.159_darwin_arm64.tar.gz'
      sha256 '7106fb7620b31d30e5bd320906f985be3d5ea6cbaafd013b16822ccfdf3f5883'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.159/aviary_v1.0.159_darwin_amd64.tar.gz'
      sha256 'b139daab809eff75adc806de101d5d7811bcf7e81a20ad0cf833c31ec36660cd'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.159/aviary_v1.0.159_linux_arm64.tar.gz'
      sha256 'e46eeae17aba11d5a6d2aaf7c5abf7cd11fa2f016b6fd2941d91a549f56c608c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.159/aviary_v1.0.159_linux_amd64.tar.gz'
      sha256 '44ef60e469b4afa0f4d58478169a55385b2db37bad23088f01ac3044bc460cb2'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
