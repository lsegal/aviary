# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.142'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.142/aviary_v1.0.142_darwin_arm64.tar.gz'
      sha256 'a599f6d188147b99e3c632a5d349e993a9372da89933e7c1de8ae581eeb87f4f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.142/aviary_v1.0.142_darwin_amd64.tar.gz'
      sha256 '450b82a95dd046bedcd9e12c21cc8b3e2eb01164bc99e8af1c5a25223fea2512'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.142/aviary_v1.0.142_linux_arm64.tar.gz'
      sha256 'b88ab8b9f217961082e4b7ce2b50564a2aa7cbf231794cc4b8a0ae6fd1443d68'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.142/aviary_v1.0.142_linux_amd64.tar.gz'
      sha256 '52871db434ae41c975374c56f4384b73d21df6c524148f620b3069f7014a15f9'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
