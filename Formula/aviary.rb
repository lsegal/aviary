# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.46'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.46/aviary_v1.0.46_darwin_arm64.tar.gz'
      sha256 '4fe58b0acd86291bb4ef62564ef1ef0aa112f3133202b9ec04cddffefc6a41d4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.46/aviary_v1.0.46_darwin_amd64.tar.gz'
      sha256 '983996f11352b2d4852f440f5378522238f8734b063e86dd05daaaadc05b1742'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.46/aviary_v1.0.46_linux_arm64.tar.gz'
      sha256 '7d163c7651671343e201ef44b2be5aed012441643a8c1d9b24ea5414808f7e77'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.46/aviary_v1.0.46_linux_amd64.tar.gz'
      sha256 'a0f422efc5acd42a186b6e01219008bf72a75aee591ed1a7e2c7c79643cf1856'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
